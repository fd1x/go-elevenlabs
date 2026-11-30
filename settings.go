package elevenlabs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"net/http"
	"time"
)

// ErrSettings means ElevenLabs accepted a voice's settings but did not store them.
var ErrSettings = errors.New("ElevenLabs did not keep the voice's settings")

// SetVoiceSettings stores a voice's own settings; nil fields stay as they are.
// The others are sent back, since the documentation does not say that an edit
// keeps what it leaves out, and the result is read again.
func (c *Client) SetVoiceSettings(ctx context.Context, key Key, id string, s VoiceSettings) error {
	if !ValidVoiceID(id) {
		return errors.New("invalid voice ID")
	}
	if err := s.Validate(); err != nil {
		return err
	}
	changes := map[string]any{}
	raw, err := json.Marshal(s)
	if err == nil {
		err = json.Unmarshal(raw, &changes)
	}
	if err != nil {
		return fmt.Errorf("encode the settings: %w", err)
	}
	if len(changes) == 0 {
		return nil
	}
	done, err := c.edit(ctx, id)
	if err != nil {
		return err
	}
	defer done()
	ctx, cancel := context.WithTimeout(ctx, min(c.timeout, 30*time.Second))
	defer cancel()
	path := voicePath(id) + "/settings"
	settings := map[string]any{}
	if err = c.list(ctx, key, path, &settings); err != nil {
		return changeTimeout(err)
	}
	if settings == nil {
		return errShape
	}
	maps.Copy(settings, changes)
	body, err := json.Marshal(settings)
	if err != nil {
		return fmt.Errorf("encode the settings: %w", err)
	}
	if _, err = c.call(ctx, key, http.MethodPost, path+"/edit", jsonType, body, maxListBytes); err != nil {
		return changeTimeout(err)
	}
	after := map[string]any{}
	if err = c.list(ctx, key, path, &after); err != nil {
		return changeTimeout(err)
	}
	for name, want := range changes {
		if !sameSetting(after[name], want) {
			return ErrSettings
		}
	}
	return nil
}

func sameSetting(got, want any) bool {
	g, isNumber := got.(float64)
	w, wantsNumber := want.(float64)
	if isNumber && wantsNumber {
		return math.Abs(g-w) < 0.005
	}
	return got == want
}
