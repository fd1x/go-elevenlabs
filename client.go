// Package elevenlabs is a client for parts of the ElevenLabs API: text to speech,
// the account's voices and models, designing voices, and the text of Studio
// projects.
//
// A generation that failed for a passing reason is retried once, so a
// failure here may have been charged twice.
package elevenlabs

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// BaseURL is ElevenLabs' own, for New.
const BaseURL = "https://api.elevenlabs.io"

// OutputFormat is asked for where a request names none, and ElevenLabs' default.
const OutputFormat = "mp3_44100_128"

const (
	// MaxAudioBytes bounds one generated clip, about 17 minutes of it.
	MaxAudioBytes = 16 << 20
	maxListBytes  = 8 << 20
	maxErrorBytes = 16 << 10
	maxPages      = 20
)

// Sentinel errors, for errors.Is.
var (
	// ErrKey means ElevenLabs refused the API key.
	ErrKey = errors.New("ElevenLabs refused the API key")
	// ErrTimeout means no answer came in time.
	ErrTimeout = errors.New("ElevenLabs did not answer in time")
	// ErrAudio means the answer was not an MP3 within MaxAudioBytes.
	ErrAudio = errors.New("ElevenLabs answered with something other than an MP3 of a sane size")
	// ErrUnreachable wraps every failure to get an answer.
	ErrUnreachable = errors.New("ElevenLabs could not be reached")
)

// StatusError is any other refusal.
type StatusError struct {
	Status int
	// Message is ElevenLabs' own, shortened and free of the key; it may be empty.
	Message string
}

// Error implements error.
func (e *StatusError) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("ElevenLabs answered %d", e.Status)
	}
	return fmt.Sprintf("ElevenLabs answered %d: %s", e.Status, e.Message)
}

var (
	voiceID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	modelID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)
	// generationID bounds what a response header may put on disk.
	generationID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
)

// ValidVoiceID reports whether id can be a voice ID; it becomes part of a URL.
func ValidVoiceID(id string) bool { return voiceID.MatchString(id) }

// ValidModelID reports whether id can be a model ID.
func ValidModelID(id string) bool { return modelID.MatchString(id) }

// VoiceSettings tunes a voice for one request; nil fields keep the voice's own.
type VoiceSettings struct {
	Stability       *float64 `json:"stability,omitempty"`
	SimilarityBoost *float64 `json:"similarity_boost,omitempty"`
	Style           *float64 `json:"style,omitempty"`
	Speed           *float64 `json:"speed,omitempty"`
	UseSpeakerBoost *bool    `json:"use_speaker_boost,omitempty"`
}

// Validate checks the ranges. Written so NaN fails too.
func (v VoiceSettings) Validate() error {
	for _, f := range []struct {
		name   string
		value  *float64
		lo, hi float64
	}{
		{"stability", v.Stability, 0, 1}, {"similarity_boost", v.SimilarityBoost, 0, 1},
		{"style", v.Style, 0, 1}, {"speed", v.Speed, 0.5, 2},
	} {
		if f.value != nil && !(*f.value >= f.lo && *f.value <= f.hi) {
			return fmt.Errorf("%s must be between %g and %g", f.name, f.lo, f.hi)
		}
	}
	return nil
}

// Request is one generation.
type Request struct {
	VoiceID  string
	ModelID  string
	Text     string
	Settings *VoiceSettings
	Seed     uint32
	// OutputFormat is one of MP3Formats; empty asks for OutputFormat.
	OutputFormat string
}

// Speech is what a generation made.
type Speech struct {
	Audio []byte
	// HistoryItemID and RequestID are ElevenLabs' own for it, empty where the
	// answer named none: the headers that carry them are undocumented.
	HistoryItemID string
	RequestID     string
}

// Voice is one voice the account has.
type Voice struct {
	ID       string `json:"voice_id"`
	Name     string `json:"name"`
	Category string `json:"category,omitempty"`
	// Description and Labels are the voice's own.
	Description string            `json:"description,omitempty"`
	Labels      map[string]string `json:"labels,omitempty"`
	// PreviewURL is a sample of the voice, whose playing costs nothing.
	PreviewURL string `json:"preview_url,omitempty"`
}

// Model is one model that speaks.
type Model struct {
	ID   string `json:"model_id"`
	Name string `json:"name"`
	// Style and SpeakerBoost say whether it takes those voice settings.
	Style        bool `json:"can_use_style"`
	SpeakerBoost bool `json:"can_use_speaker_boost"`
}

// Client calls the API.
type Client struct {
	base    string
	timeout time.Duration
	http    *http.Client

	// editing has the voices being changed, so that two changes to one do not
	// each send back what they read. A channel closes when its change is over.
	mu      sync.Mutex
	editing map[string]chan struct{}
}

// New returns a client for base, usually BaseURL; generations take at most timeout.
func New(base string, timeout time.Duration) *Client {
	return &Client{base: strings.TrimRight(base, "/"), timeout: timeout, http: &http.Client{
		// net/http forwards xi-api-key to wherever a redirect points.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// Generate speaks the text as an MP3.
func (c *Client) Generate(ctx context.Context, key Key, r Request) (Speech, error) {
	if !ValidVoiceID(r.VoiceID) || !ValidModelID(r.ModelID) {
		return Speech{}, errors.New("invalid voice or model ID")
	}
	if r.Settings != nil {
		if err := r.Settings.Validate(); err != nil {
			return Speech{}, err
		}
	}
	if err := validateFormat(r.OutputFormat); err != nil {
		return Speech{}, err
	}
	body, err := json.Marshal(struct {
		Text     string         `json:"text"`
		ModelID  string         `json:"model_id"`
		Settings *VoiceSettings `json:"voice_settings,omitempty"`
		Seed     uint32         `json:"seed"`
	}{r.Text, r.ModelID, r.Settings, r.Seed})
	if err != nil {
		return Speech{}, fmt.Errorf("encode the request: %w", err)
	}
	path := "/v1/text-to-speech/" + url.PathEscape(r.VoiceID) + "?output_format=" + cmp.Or(r.OutputFormat, OutputFormat)
	audio, header, err := c.generateOnce(ctx, key, path, body)
	if retriable(err) && ctx.Err() == nil {
		pause := time.NewTimer(retryPause)
		select {
		case <-pause.C:
		case <-ctx.Done():
			pause.Stop()
		}
		// Both can be ready at once, and select picks either; a caller that gave up gets the first failure.
		if ctx.Err() == nil {
			audio, header, err = c.generateOnce(ctx, key, path, body)
		}
	}
	if errors.Is(err, errTooLarge) {
		return Speech{}, ErrAudio
	}
	if err != nil {
		return Speech{}, err
	}
	// The reference does not name the response's content type, so the bytes decide.
	if !isMP3(audio) {
		return Speech{}, ErrAudio
	}
	named := func(name string) string {
		id := header.Get(name)
		if !generationID.MatchString(id) || leaks(id, key.Reveal()) {
			return ""
		}
		return id
	}
	return Speech{Audio: audio, HistoryItemID: named("history-item-id"), RequestID: named("request-id")}, nil
}

// retryPause is the wait before a generation's one retry.
var retryPause = 5 * time.Second

func (c *Client) generateOnce(ctx context.Context, key Key, path string, body []byte) ([]byte, http.Header, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	return c.exchange(ctx, key, http.MethodPost, path, jsonType, body, MaxAudioBytes)
}

// retriable is a failure that may pass on a second try: ElevenLabs was not
// reached, did not answer in time, or failed on its side. A refusal is final,
// and so is an answer that arrived but was cut short: that generation was made.
func retriable(err error) bool {
	if errors.As(err, new(answered)) {
		return false
	}
	var status *StatusError
	if errors.As(err, &status) {
		return status.Status >= 500 && status.Status <= 599
	}
	return errors.Is(err, ErrUnreachable) || errors.Is(err, ErrTimeout)
}

func isMP3(b []byte) bool {
	return bytes.HasPrefix(b, []byte("ID3")) || (len(b) > 2 && b[0] == 0xFF && b[1]&0xE0 == 0xE0)
}

// Voices lists the account's voices.
func (c *Client) Voices(ctx context.Context, key Key) ([]Voice, error) {
	ctx, cancel := context.WithTimeout(ctx, min(c.timeout, 20*time.Second))
	defer cancel()
	voices, seen := []Voice{}, map[string]bool{}
	query := url.Values{"page_size": {"100"}, "include_total_count": {"false"}}
	for range maxPages {
		var page struct {
			Voices  []Voice `json:"voices"`
			HasMore bool    `json:"has_more"`
			Next    string  `json:"next_page_token"`
		}
		if err := c.list(ctx, key, "/v2/voices?"+query.Encode(), &page); err != nil {
			return nil, err
		}
		for _, v := range page.Voices {
			// The first page may hold default voices that come again later.
			if ValidVoiceID(v.ID) && !seen[v.ID] {
				seen[v.ID] = true
				voices = append(voices, v)
			}
		}
		if !page.HasMore || page.Next == "" {
			return voices, nil
		}
		query.Set("next_page_token", page.Next)
	}
	return voices, nil
}

// Models lists the models that can speak.
func (c *Client) Models(ctx context.Context, key Key) ([]Model, error) {
	ctx, cancel := context.WithTimeout(ctx, min(c.timeout, 20*time.Second))
	defer cancel()
	var all []struct {
		Model
		Speaks bool `json:"can_do_text_to_speech"`
	}
	if err := c.list(ctx, key, "/v1/models", &all); err != nil {
		return nil, err
	}
	models := []Model{}
	for _, m := range all {
		if m.Speaks && ValidModelID(m.ID) {
			models = append(models, m.Model)
		}
	}
	return models, nil
}

func (c *Client) list(ctx context.Context, key Key, path string, dst any) error {
	b, err := c.call(ctx, key, http.MethodGet, path, "", nil, maxListBytes)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, dst); err != nil {
		return &StatusError{Status: http.StatusOK, Message: "JSON of an unexpected shape"}
	}
	return nil
}

var errTooLarge = errors.New("ElevenLabs answered with too much data")

const jsonType = "application/json"

func (c *Client) call(ctx context.Context, key Key, method, path, contentType string, body []byte, limit int64) ([]byte, error) {
	b, _, err := c.exchange(ctx, key, method, path, contentType, body, limit)
	return b, err
}

func (c *Client) exchange(ctx context.Context, key Key, method, path, contentType string, body []byte, limit int64) ([]byte, http.Header, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, bytes.NewReader(body))
	if err != nil {
		return nil, nil, errors.New("build the ElevenLabs request")
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("xi-api-key", key.Reveal())
	resp, err := c.http.Do(req) //nolint:gosec // the base URL is the operator's own configuration
	if err != nil {
		return nil, nil, transportError(ctx, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBytes))
		said := message(b, key.Reveal())
		if resp.StatusCode == http.StatusUnauthorized {
			return nil, nil, because(ErrKey, said)
		}
		return nil, nil, &StatusError{Status: resp.StatusCode, Message: said}
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, nil, answered{transportError(ctx, err)}
	}
	if int64(len(b)) > limit {
		return nil, nil, errTooLarge
	}
	return b, resp.Header, nil
}

// because adds ElevenLabs' own reason: a key that only lacks a permission is
// refused with the same status as a wrong one.
func because(err error, said string) error {
	if said == "" {
		return err
	}
	return fmt.Errorf("%w: %s", err, said)
}

// answered is a failure after ElevenLabs had answered, so a generation was made.
type answered struct{ error }

func (a answered) Unwrap() error { return a.error }

func transportError(ctx context.Context, err error) error {
	var timeout interface{ Timeout() bool }
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || (errors.As(err, &timeout) && timeout.Timeout()) {
		return ErrTimeout
	}
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	return fmt.Errorf("%w: %w", ErrUnreachable, err)
}

// message reads the sentence out of an error body, whose detail is an object
// with a message, a list of validation failures, or plain text.
func message(body []byte, key string) string {
	var outer struct {
		Detail json.RawMessage `json:"detail"`
	}
	if json.Unmarshal(body, &outer) != nil {
		return ""
	}
	var text string
	var object struct {
		Message string `json:"message"`
	}
	var list []struct {
		Msg string `json:"msg"`
	}
	switch {
	case json.Unmarshal(outer.Detail, &text) == nil:
	case json.Unmarshal(outer.Detail, &object) == nil:
		text = object.Message
	case json.Unmarshal(outer.Detail, &list) == nil && len(list) > 0:
		text = list[0].Msg
	}
	text = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if !strconv.IsPrint(r) {
			return ' '
		}
		return r
	}, text)), " ")
	if leaks(text, key) {
		return ""
	}
	if r := []rune(text); len(r) > 160 {
		text = string(r[:160])
	}
	return text
}

// leaks reports whether text holds any 6 consecutive characters of the key:
// some APIs quote part of a wrong key back.
func leaks(text, key string) bool {
	for i := 0; i+6 <= len(key); i++ {
		if strings.Contains(text, key[i:i+6]) {
			return true
		}
	}
	return false
}
