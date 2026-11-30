package elevenlabs

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ErrNoSample means a voice has no sample, or one somewhere unexpected.
var ErrNoSample = errors.New("ElevenLabs has no sample of this voice")

// Sample fetches the MP3 that introduces a voice. It costs nothing, and the key
// is not sent to where the sample is kept.
func (c *Client) Sample(ctx context.Context, key Key, id string) ([]byte, error) {
	if !ValidVoiceID(id) {
		return nil, errors.New("invalid voice ID")
	}
	ctx, cancel := context.WithTimeout(ctx, min(c.timeout, 20*time.Second))
	defer cancel()
	var v Voice
	if err := c.list(ctx, key, voicePath(id), &v); err != nil {
		return nil, sampleTimeout(err)
	}
	if !c.keepsSamples(v.PreviewURL) {
		return nil, ErrNoSample
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.PreviewURL, nil)
	if err != nil {
		return nil, ErrNoSample
	}
	resp, err := c.http.Do(req) //nolint:gosec // keepsSamples limits the address
	if err != nil {
		return nil, sampleTimeout(transportError(ctx, err))
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, &StatusError{Status: resp.StatusCode}
	}
	audio, err := io.ReadAll(io.LimitReader(resp.Body, MaxAudioBytes+1))
	if err != nil {
		return nil, sampleTimeout(transportError(ctx, err))
	}
	// Some samples are served as text/plain, so the bytes decide.
	if len(audio) > MaxAudioBytes || !isMP3(audio) {
		return nil, ErrAudio
	}
	return audio, nil
}

// keepsSamples reports whether an address is ElevenLabs', so that no answer of
// theirs makes this process fetch from elsewhere.
func (c *Client) keepsSamples(address string) bool {
	u, err := url.Parse(address)
	if err != nil || u.User != nil || strings.Contains(u.Path, "..") {
		return false
	}
	if base, berr := url.Parse(c.base); berr == nil && u.Scheme == base.Scheme && u.Host == base.Host {
		return true
	}
	return u.Scheme == "https" && (strings.HasSuffix(u.Host, ".elevenlabs.io") ||
		u.Host == "storage.googleapis.com" && strings.HasPrefix(u.Path, "/eleven-public-prod/"))
}

// ErrSampleTimeout is ErrTimeout where nothing can have been charged.
var ErrSampleTimeout = errors.New("ElevenLabs did not send the sample in time")

func sampleTimeout(err error) error {
	if errors.Is(err, ErrTimeout) {
		return ErrSampleTimeout
	}
	return err
}
