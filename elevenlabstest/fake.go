// Package elevenlabstest is a fake ElevenLabs API. It shares no code with the
// client, so the two are checked against each other.
package elevenlabstest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Call is one generation the fake was asked for.
type Call struct {
	Path, Query, Key string
	Body             map[string]any
}

// Fake implements http.Handler. Set its fields before serving.
type Fake struct {
	// Key is the only key accepted; "" accepts any.
	Key string
	// Delay holds back each generation.
	Delay time.Duration
	// Respond, when set, answers generations instead.
	Respond http.HandlerFunc
	// NoStudio refuses the Studio API, as for an account without access.
	NoStudio bool
	// NoVoiceDesign refuses designs, as for a key without the permission.
	NoVoiceDesign bool
	// Rewrite, when set, changes the text of every block it is sent.
	Rewrite func(string) string

	mu       sync.Mutex
	calls    []Call
	projects []*FakeProject
	lastID   int
	writes   int
	designs  []map[string]any
	saved    []SavedVoice
}

// Calls returns the generations asked for, in order.
func (f *Fake) Calls() []Call {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Call(nil), f.calls...)
}

// ServeHTTP implements http.Handler.
func (f *Fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	key := r.Header.Get("xi-api-key")
	if key == "" || (f.Key != "" && key != f.Key) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"detail":{"status":"invalid_api_key","message":"Invalid API key"}}`)
		return
	}
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/v2/voices":
		// Two pages, the second repeating a voice.
		if r.URL.Query().Get("next_page_token") == "" {
			_, _ = io.WriteString(w, `{"voices":[{"voice_id":"voiceA","name":"Anna","category":"premade"}],"has_more":true,"total_count":2,"next_page_token":"p2"}`)
			return
		}
		_, _ = io.WriteString(w, `{"voices":[{"voice_id":"voiceA","name":"Anna"},{"voice_id":"voiceB","name":"Ben & Co"}],"has_more":false,"total_count":2,"next_page_token":null}`)
	case r.Method == http.MethodGet && r.URL.Path == "/v1/models":
		_, _ = io.WriteString(w, `[{"model_id":"eleven_v4","name":"Eleven v4","can_do_text_to_speech":true,"can_use_style":false,"can_use_speaker_boost":false},{"model_id":"eleven_multilingual_v2","name":"Multilingual v2","can_do_text_to_speech":true,"can_use_style":true,"can_use_speaker_boost":true},{"model_id":"eleven_sts","name":"Speech to speech","can_do_text_to_speech":false}]`)
	case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/v1/text-to-speech/"):
		f.generate(w, r, key)
	case r.Method == http.MethodPost && r.URL.Path == "/v1/text-to-voice/design":
		f.design(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/v1/text-to-voice":
		f.save(w, r)
	case strings.HasPrefix(r.URL.Path, "/v1/studio/projects"):
		f.studio(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (f *Fake) generate(w http.ResponseWriter, r *http.Request, key string) {
	call := Call{Path: r.URL.Path, Query: r.URL.RawQuery, Key: key}
	if err := json.NewDecoder(r.Body).Decode(&call.Body); err != nil {
		w.WriteHeader(http.StatusUnprocessableEntity)
		return
	}
	f.mu.Lock()
	f.calls = append(f.calls, call)
	n := len(f.calls)
	f.mu.Unlock()
	if f.Respond != nil {
		f.Respond(w, r)
		return
	}
	select {
	case <-time.After(f.Delay):
	case <-r.Context().Done():
		return
	}
	w.Header().Set("Content-Type", "audio/mpeg")
	_, _ = w.Write(MP3(n))
}

// MP3 is a second of silence whose bytes differ for each n.
func MP3(n int) []byte {
	// 12 bytes of title, so a 22-byte frame.
	title := fmt.Sprintf("\x00take %06d", n)
	frame := append([]byte("TIT2\x00\x00\x00"), 12, 0, 0)
	frame = append(frame, title...)
	out := append([]byte("ID3\x03\x00\x00\x00\x00\x00"), 22)
	out = append(out, frame...)
	// One MPEG-1 layer III frame, 128 kbit/s at 44.1 kHz.
	silence := append([]byte{0xFF, 0xFB, 0x90, 0x64}, make([]byte, 413)...)
	return append(out, bytes.Repeat(silence, 38)...)
}
