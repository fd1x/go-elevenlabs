package elevenlabstest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
)

// FakeVoice is one voice on the account.
type FakeVoice struct {
	ID, Name, Category, Description, PreviewURL string
	Labels                                      map[string]string
}

func (v *FakeVoice) json() map[string]any {
	out := map[string]any{"voice_id": v.ID, "name": v.Name, "labels": v.Labels, "description": nil}
	if v.Category != "" {
		out["category"] = v.Category
	}
	if v.PreviewURL != "" {
		out["preview_url"] = v.PreviewURL
	}
	if v.Description != "" {
		out["description"] = v.Description
	}
	return out
}

// Voices lets fn read and change the account's voices.
func (f *Fake) Voices(fn func(*[]*FakeVoice)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stock()
	fn(&f.voices)
}

func (f *Fake) stock() {
	if f.voices == nil {
		f.voices = []*FakeVoice{{ID: "voiceA", Name: "Anna", Category: "premade"}, {ID: "voiceB", Name: "Ben & Co"}}
	}
}

// Two pages, the second repeating the first one's voice.
func (f *Fake) listVoices(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stock()
	list := []any{}
	for _, v := range f.voices {
		list = append(list, v.json())
	}
	if len(list) > 1 && r.URL.Query().Get("next_page_token") == "" {
		answer(w, map[string]any{"voices": list[:1], "has_more": true, "next_page_token": "p2"})
		return
	}
	answer(w, map[string]any{"voices": list, "has_more": false, "next_page_token": nil})
}

func (f *Fake) voice(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stock()
	id, edit := strings.CutSuffix(strings.TrimPrefix(r.URL.Path, "/v1/voices/"), "/edit")
	i := slices.IndexFunc(f.voices, func(v *FakeVoice) bool { return v.ID == id })
	if i < 0 {
		refuse(w, "A voice with that ID does not exist.")
		return
	}
	v := f.voices[i]
	switch {
	case r.Method == http.MethodGet && !edit:
		answer(w, v.json())
	case v.Category == "premade":
		refuse(w, "A stock voice cannot be changed.")
	case r.Method == http.MethodDelete && !edit:
		f.voices = slices.Delete(f.voices, i, i+1)
		answer(w, map[string]string{"status": "ok"})
	case r.Method == http.MethodPost && edit:
		// Replaces everything unless KeepOmitted, the harshest reading of the documentation.
		var labels map[string]string
		if r.ParseMultipartForm(1<<20) != nil || r.FormValue("name") == "" || json.Unmarshal([]byte(r.FormValue("labels")), &labels) != nil { //nolint:gosec // a fake, for tests
			w.WriteHeader(http.StatusUnprocessableEntity)
			return
		}
		description, sent := r.FormValue("description"), r.MultipartForm.Value["description"] != nil
		if n := len([]rune(description)); n > 500 {
			refuse(w, fmt.Sprintf("The provided voice description is too long. Received %d characters, but the maximum is 500.", n))
			return
		}
		v.Name = r.FormValue("name")
		if sent || !f.KeepOmitted {
			v.Description = description
		}
		if !f.DropLabels {
			v.Labels = labels
		}
		answer(w, map[string]string{"status": "ok"})
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func refuse(w http.ResponseWriter, why string) {
	w.WriteHeader(http.StatusBadRequest)
	answer(w, map[string]any{"detail": map[string]string{"message": why}})
}
