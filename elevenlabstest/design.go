package elevenlabstest

import (
	"encoding/json"
	"io"
	"net/http"
)

// SavedVoice is a voice made from a preview.
type SavedVoice struct {
	ID, Name, Description, Preview string
}

// Designs returns the bodies of the designs asked for, in order.
func (f *Fake) Designs() []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]map[string]any(nil), f.designs...)
}

// Saved returns the voices made from previews, in order.
func (f *Fake) Saved() []SavedVoice {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]SavedVoice(nil), f.saved...)
}

func (f *Fake) design(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if json.NewDecoder(r.Body).Decode(&body) != nil {
		w.WriteHeader(http.StatusUnprocessableEntity)
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.designs = append(f.designs, body)
	if f.NoVoiceDesign {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"detail":{"status":"missing_permissions","message":"The API key you used is missing the permission voice_generation to execute this operation."}}`)
		return
	}
	text, _ := body["text"].(string)
	if text == "" {
		text = "A text the fake wrote."
	}
	previews := []any{}
	for range 3 {
		id := f.id("preview")
		previews = append(previews, map[string]any{"generated_voice_id": id, "audio_base_64": MP3(f.lastID),
			"media_type": "audio/mpeg", "duration_secs": 1.0, "language": "en"})
	}
	answer(w, map[string]any{"previews": previews, "text": text})
}

func (f *Fake) save(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name        string `json:"voice_name"`
		Description string `json:"voice_description"`
		Preview     string `json:"generated_voice_id"`
	}
	if json.NewDecoder(r.Body).Decode(&body) != nil || body.Name == "" || body.Preview == "" {
		w.WriteHeader(http.StatusUnprocessableEntity)
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	v := SavedVoice{ID: f.id("voice"), Name: body.Name, Description: body.Description, Preview: body.Preview}
	f.saved = append(f.saved, v)
	answer(w, map[string]any{"voice_id": v.ID, "name": v.Name, "category": "generated"})
}
