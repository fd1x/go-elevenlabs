package elevenlabstest

import (
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"
)

// Settings returns a voice's own settings.
func (f *Fake) Settings(id string) map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.settingsOf(id)
}

func (f *Fake) settingsOf(id string) map[string]any {
	out := map[string]any{"stability": 0.5, "similarity_boost": 0.75, "style": 0.0, "speed": 1.0, "use_speaker_boost": true}
	maps.Copy(out, f.settings[id])
	return out
}

// An edit resets what it leaves out, the harshest reading of the documentation.
func (f *Fake) voiceSettings(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stock()
	id, action, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/v1/voices/"), "/settings")
	if !slices.ContainsFunc(f.voices, func(v *FakeVoice) bool { return v.ID == id }) &&
		!slices.ContainsFunc(f.saved, func(v SavedVoice) bool { return v.ID == id }) {
		refuse(w, "A voice with that ID does not exist.")
		return
	}
	switch {
	case r.Method == http.MethodGet && action == "":
		answer(w, f.settingsOf(id))
	case r.Method == http.MethodPost && action == "/edit":
		var body map[string]any
		if json.NewDecoder(r.Body).Decode(&body) != nil {
			w.WriteHeader(http.StatusUnprocessableEntity)
			return
		}
		if f.settings == nil {
			f.settings = map[string]map[string]any{}
		}
		if !f.DropSettings {
			f.settings[id] = body
		}
		answer(w, map[string]string{"status": "ok"})
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}
