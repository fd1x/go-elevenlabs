package elevenlabs_test

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fd1x/go-elevenlabs"
	"github.com/fd1x/go-elevenlabs/elevenlabstest"
)

var design = elevenlabs.DesignRequest{Description: "A cheerful young reindeer", ModelID: elevenlabs.DesignModelV2}

func TestAVoiceIsDesignedAndSaved(t *testing.T) {
	fake := &elevenlabstest.Fake{Key: key.Reveal()}
	c := newClient(t, fake, time.Second)
	d, err := c.DesignVoice(t.Context(), key, design)
	require.NoError(t, err)
	require.Len(t, d.Previews, 3)
	assert.Equal(t, elevenlabstest.MP3(1), d.Previews[0].Audio)
	assert.NotEmpty(t, d.Text)
	assert.Equal(t, map[string]any{"voice_description": design.Description, "model_id": design.ModelID, "auto_generate_text": true}, fake.Designs()[0])

	r := design
	r.Text = strings.Repeat("Hello ", 20)
	_, err = c.DesignVoice(t.Context(), key, r)
	require.NoError(t, err)
	assert.Equal(t, r.Text, fake.Designs()[1]["text"])
	assert.Equal(t, false, fake.Designs()[1]["auto_generate_text"])

	r.OutputFormat = "mp3_44100_192"
	_, err = c.DesignVoice(t.Context(), key, r)
	require.NoError(t, err)
	assert.Equal(t, []string{elevenlabs.OutputFormat, elevenlabs.OutputFormat, "mp3_44100_192"}, fake.DesignFormats())
	assert.Equal(t, "en", d.Previews[0].Language)

	id, err := c.SaveVoice(t.Context(), key, elevenlabs.NewVoice{Preview: d.Previews[1].ID, Name: "Mitzi", Description: design.Description, Labels: map[string]string{"language": "en"}})
	require.NoError(t, err)
	assert.Equal(t, []elevenlabstest.SavedVoice{{ID: id, Name: "Mitzi", Description: design.Description, Preview: d.Previews[1].ID, Labels: map[string]string{"language": "en"}}}, fake.Saved())
}

func TestABadDesignIsRefusedWithoutCalling(t *testing.T) {
	fake := &elevenlabstest.Fake{}
	c := newClient(t, fake, time.Second)
	for name, change := range map[string]func(*elevenlabs.DesignRequest){
		"short":      func(r *elevenlabs.DesignRequest) { r.Description = "short" },
		"long":       func(r *elevenlabs.DesignRequest) { r.Description = strings.Repeat("é", 1001) },
		"short text": func(r *elevenlabs.DesignRequest) { r.Text = strings.Repeat("a", 99) },
		"long text":  func(r *elevenlabs.DesignRequest) { r.Text = strings.Repeat("a", 1001) },
		"format":     func(r *elevenlabs.DesignRequest) { r.OutputFormat = "pcm_44100" },
		"model":      func(r *elevenlabs.DesignRequest) { r.ModelID = "eleven_v4" },
	} {
		r := design
		change(&r)
		_, err := c.DesignVoice(t.Context(), key, r)
		require.Error(t, err, name)
	}
	_, err := c.SaveVoice(t.Context(), key, elevenlabs.NewVoice{Preview: "../x", Name: "Mitzi", Description: design.Description})
	require.Error(t, err)
	assert.Empty(t, fake.Designs())
}

func TestDesignAnswersAreChecked(t *testing.T) {
	answer := func(v any) http.HandlerFunc {
		b, err := json.Marshal(v)
		require.NoError(t, err)
		return func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(b) }
	}
	preview := func(id string, audio []byte) any {
		return map[string]any{"previews": []any{map[string]any{"generated_voice_id": id, "audio_base_64": audio}}}
	}
	var status *elevenlabs.StatusError
	for name, v := range map[string]any{"nothing": map[string]any{}, "id": preview("../x", elevenlabstest.MP3(1)), "base64": map[string]any{"previews": []any{map[string]any{"audio_base_64": "!"}}}} {
		_, err := newClient(t, answer(v), time.Second).DesignVoice(t.Context(), key, design)
		require.ErrorAs(t, err, &status, name)
	}
	_, err := newClient(t, answer(preview("p1", []byte("<html>"))), time.Second).DesignVoice(t.Context(), key, design)
	require.ErrorIs(t, err, elevenlabs.ErrAudio)
	_, err = newClient(t, answer(map[string]any{"voice_id": ""}), time.Second).SaveVoice(t.Context(), key, elevenlabs.NewVoice{Preview: "p1", Name: "Mitzi"})
	require.ErrorAs(t, err, &status)

	_, err = newClient(t, &elevenlabstest.Fake{NoVoiceDesign: true}, time.Second).DesignVoice(t.Context(), key, design)
	require.ErrorIs(t, err, elevenlabs.ErrKey)
	require.ErrorContains(t, err, "voice_generation")
}

func TestASaveThatTimesOutSaysItMayHaveHappened(t *testing.T) {
	slow := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		<-r.Context().Done()
	})
	c := newClient(t, slow, 50*time.Millisecond)
	_, err := c.SaveVoice(t.Context(), key, elevenlabs.NewVoice{Preview: "p1", Name: "Mitzi"})
	require.ErrorIs(t, err, elevenlabs.ErrVoiceTimeout)
	_, err = c.DesignVoice(t.Context(), key, design)
	require.ErrorIs(t, err, elevenlabs.ErrTimeout)
}
