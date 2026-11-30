package elevenlabs_test

import (
	"io"
	"math"
	"net/http"
	"testing"
	"time"

	"github.com/fd1x/go-elevenlabs"
	"github.com/fd1x/go-elevenlabs/elevenlabstest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAVoicesSettingsAreSetAndTheRestIsKept(t *testing.T) {
	fake := &elevenlabstest.Fake{}
	c := newClient(t, fake, time.Second)
	slow, steady, near, off := 0.9, 0.3, 0.95, false
	require.NoError(t, c.SetVoiceSettings(t.Context(), key, "voiceB", elevenlabs.VoiceSettings{Speed: &slow, UseSpeakerBoost: &off}))
	require.NoError(t, c.SetVoiceSettings(t.Context(), key, "voiceB", elevenlabs.VoiceSettings{Stability: &steady, SimilarityBoost: &near}))
	want := map[string]any{"stability": 0.3, "similarity_boost": 0.95, "style": 0.0, "speed": 0.9, "use_speaker_boost": false}
	assert.Equal(t, want, fake.Settings("voiceB"))
}

func TestBadSettingsAreRefused(t *testing.T) {
	fake := &elevenlabstest.Fake{}
	c := newClient(t, fake, time.Second)
	half, nan := 0.5, math.NaN()
	some := elevenlabs.VoiceSettings{Stability: &half}
	for _, id := range []string{"nope", "../x"} {
		require.Error(t, c.SetVoiceSettings(t.Context(), key, id, some), id)
	}
	require.ErrorContains(t, c.SetVoiceSettings(t.Context(), key, "voiceB", elevenlabs.VoiceSettings{Stability: &nan}), "stability")
	require.NoError(t, c.SetVoiceSettings(t.Context(), key, "nope", elevenlabs.VoiceSettings{}), "nothing to change")

	fake.DropSettings = true
	low := 0.1
	require.ErrorIs(t, c.SetVoiceSettings(t.Context(), key, "voiceB", elevenlabs.VoiceSettings{Stability: &low}), elevenlabs.ErrSettings)

	slow := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		<-r.Context().Done()
	})
	require.ErrorIs(t, newClient(t, slow, 50*time.Millisecond).SetVoiceSettings(t.Context(), key, "voiceB", some), elevenlabs.ErrChangeTimeout)
	null := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "null") })
	require.Error(t, newClient(t, null, time.Second).SetVoiceSettings(t.Context(), key, "voiceB", some))
}
