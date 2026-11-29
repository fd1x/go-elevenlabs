package elevenlabs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
	"unicode/utf8"
)

// The models that design voices.
const (
	DesignModelV2 = "eleven_multilingual_ttv_v2"
	DesignModelV3 = "eleven_ttv_v3"
)

// What ElevenLabs takes, in characters.
const (
	MinDescriptionChars = 20
	MaxDescriptionChars = 1000
	MinPreviewChars     = 100
	MaxPreviewChars     = 1000
)

// maxDesignBytes bounds a design's answer: a few previews of at most
// MaxPreviewChars each, in base64.
const maxDesignBytes = 32 << 20

// ErrVoiceTimeout means no answer came in time, so the voice may have been saved.
var ErrVoiceTimeout = errors.New("ElevenLabs did not answer in time, so the voice may have been saved: look for it there before trying again")

// DesignRequest asks for previews of a new voice.
type DesignRequest struct {
	Description string
	// Text is what the previews say; empty lets ElevenLabs write it.
	Text    string
	ModelID string
}

// Validate checks what ElevenLabs would refuse.
func (r DesignRequest) Validate() error {
	if n := utf8.RuneCountInString(r.Description); n < MinDescriptionChars || n > MaxDescriptionChars {
		return fmt.Errorf("the description must be %d to %d characters", MinDescriptionChars, MaxDescriptionChars)
	}
	if n := utf8.RuneCountInString(r.Text); n != 0 && (n < MinPreviewChars || n > MaxPreviewChars) {
		return fmt.Errorf("the preview text must be empty or %d to %d characters", MinPreviewChars, MaxPreviewChars)
	}
	if r.ModelID != DesignModelV2 && r.ModelID != DesignModelV3 {
		return fmt.Errorf("the model must be %s or %s", DesignModelV2, DesignModelV3)
	}
	return nil
}

// Preview is one voice a design offers. It is not on the account until
// SaveVoice.
type Preview struct {
	ID string
	// Audio is an MP3.
	Audio   []byte
	Seconds float64
}

// Design is what DesignVoice answers.
type Design struct {
	// Text is what the previews say.
	Text     string
	Previews []Preview
}

// DesignVoice makes previews of a voice from its description.
func (c *Client) DesignVoice(ctx context.Context, key Key, r DesignRequest) (Design, error) {
	if err := r.Validate(); err != nil {
		return Design{}, err
	}
	body, err := json.Marshal(struct {
		Description string `json:"voice_description"`
		ModelID     string `json:"model_id"`
		Text        string `json:"text,omitempty"`
		Auto        bool   `json:"auto_generate_text"`
	}{r.Description, r.ModelID, r.Text, r.Text == ""})
	if err != nil {
		return Design{}, fmt.Errorf("encode the request: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	b, err := c.call(ctx, key, http.MethodPost, "/v1/text-to-voice/design?output_format="+OutputFormat, jsonType, body, maxDesignBytes)
	if errors.Is(err, errTooLarge) {
		return Design{}, ErrAudio
	}
	if err != nil {
		return Design{}, err
	}
	var answer struct {
		Text     string `json:"text"`
		Previews []struct {
			ID      string  `json:"generated_voice_id"`
			Audio   []byte  `json:"audio_base_64"`
			Seconds float64 `json:"duration_secs"`
		} `json:"previews"`
	}
	if json.Unmarshal(b, &answer) != nil || len(answer.Previews) == 0 {
		return Design{}, errShape
	}
	out := Design{Text: answer.Text}
	for _, p := range answer.Previews {
		if !ValidVoiceID(p.ID) {
			return Design{}, errShape
		}
		if !isMP3(p.Audio) {
			return Design{}, ErrAudio
		}
		out.Previews = append(out.Previews, Preview{ID: p.ID, Audio: p.Audio, Seconds: p.Seconds})
	}
	return out, nil
}

// SaveVoice puts a preview on the account and returns the new voice's ID.
func (c *Client) SaveVoice(ctx context.Context, key Key, preview, name, description string) (string, error) {
	if !ValidVoiceID(preview) {
		return "", errors.New("invalid preview ID")
	}
	body, err := json.Marshal(map[string]string{"voice_name": name, "voice_description": description, "generated_voice_id": preview})
	if err != nil {
		return "", fmt.Errorf("encode the request: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, min(c.timeout, 30*time.Second))
	defer cancel()
	b, err := c.call(ctx, key, http.MethodPost, "/v1/text-to-voice", jsonType, body, maxListBytes)
	if errors.Is(err, ErrTimeout) {
		return "", ErrVoiceTimeout
	}
	if err != nil {
		return "", err
	}
	var v Voice
	if json.Unmarshal(b, &v) != nil || !ValidVoiceID(v.ID) {
		return "", errShape
	}
	return v.ID, nil
}
