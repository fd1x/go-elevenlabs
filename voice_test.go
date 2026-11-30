package elevenlabs_test

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fd1x/go-elevenlabs"
	"github.com/fd1x/go-elevenlabs/elevenlabstest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestALabelIsSetAndTheRestOfTheVoiceIsKept(t *testing.T) {
	fake := &elevenlabstest.Fake{}
	c := newClient(t, fake, time.Second)
	before := elevenlabstest.FakeVoice{ID: "mine", Name: "Sam", Category: "generated", Description: "A ghost", Labels: map[string]string{"accent": "Irish"}}
	var v *elevenlabstest.FakeVoice
	fake.Voices(func(all *[]*elevenlabstest.FakeVoice) {
		mine := before
		v = &mine
		*all = append(*all, v)
	})
	require.NoError(t, c.SetVoiceLabel(t.Context(), key, "mine", "soundoff", "hidden"))
	after := before
	after.Labels = map[string]string{"accent": "Irish", "soundoff": "hidden"}
	assert.Equal(t, after, *v)
	voices, err := c.Voices(t.Context(), key)
	require.NoError(t, err)
	assert.Contains(t, voices, elevenlabs.Voice{ID: "mine", Name: "Sam", Category: "generated", Description: "A ghost", Labels: after.Labels})

	require.NoError(t, c.SetVoiceLabel(t.Context(), key, "mine", "soundoff", ""))
	assert.Equal(t, before, *v)

	fake.DropLabels = true
	require.ErrorIs(t, c.SetVoiceLabel(t.Context(), key, "mine", "soundoff", "hidden"), elevenlabs.ErrLabel)
	for _, id := range []string{"voiceA", "nope", "../x"} {
		require.Error(t, c.SetVoiceLabel(t.Context(), key, id, "soundoff", "hidden"), id)
	}
}

func TestLabelsSetAtOnceAreAllKept(t *testing.T) {
	fake := &elevenlabstest.Fake{}
	c := newClient(t, fake, 5*time.Second)
	labels := []string{"a", "b", "c", "d", "e", "f"}
	errs := make(chan error, len(labels))
	var wg sync.WaitGroup
	for _, label := range labels {
		wg.Go(func() { errs <- c.SetVoiceLabel(t.Context(), key, "voiceB", label, "x") })
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
	fake.Voices(func(all *[]*elevenlabstest.FakeVoice) { assert.Len(t, (*all)[1].Labels, len(labels)) })
}

func TestAWaitingChangeIsGivenUpAndOtherVoicesGoOn(t *testing.T) {
	began, release := make(chan struct{}), make(chan struct{})
	fake := &elevenlabstest.Fake{}
	c := newClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/edit") && strings.Contains(r.URL.Path, "voiceB") {
			close(began)
			<-release
		}
		fake.ServeHTTP(w, r)
	}), 5*time.Second)
	fake.Voices(func(all *[]*elevenlabstest.FakeVoice) {
		*all = append(*all, &elevenlabstest.FakeVoice{ID: "voiceC", Name: "Cleo", Category: "generated"})
	})
	first := make(chan error, 1)
	go func() { first <- c.SetVoiceLabel(t.Context(), key, "voiceB", "a", "x") }()
	<-began
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	half := 0.5
	require.ErrorIs(t, c.SetVoiceSettings(ctx, key, "voiceB", elevenlabs.VoiceSettings{Stability: &half}), context.Canceled)
	require.NoError(t, c.SetVoiceLabel(t.Context(), key, "voiceC", "a", "x"))
	close(release)
	require.NoError(t, <-first)
}

func TestAVoiceIsDeleted(t *testing.T) {
	c := newClient(t, &elevenlabstest.Fake{}, time.Second)
	require.NoError(t, c.DeleteVoice(t.Context(), key, "voiceB"))
	voices, err := c.Voices(t.Context(), key)
	require.NoError(t, err)
	assert.Equal(t, []elevenlabs.Voice{{ID: "voiceA", Name: "Anna", Category: "premade"}}, voices)
	for _, id := range []string{"voiceA", "voiceB", "../x"} {
		require.Error(t, c.DeleteVoice(t.Context(), key, id), id)
	}
}

func TestASlowChangeSaysTheVoiceMayHaveChanged(t *testing.T) {
	slow := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		<-r.Context().Done()
	})
	c := newClient(t, slow, 50*time.Millisecond)
	require.ErrorIs(t, c.DeleteVoice(t.Context(), key, "voiceB"), elevenlabs.ErrChangeTimeout)
	require.ErrorIs(t, c.SetVoiceLabel(t.Context(), key, "voiceB", "soundoff", "hidden"), elevenlabs.ErrChangeTimeout)
}

func TestADescriptionTooLongToSendBackIsLeftOut(t *testing.T) {
	fake := &elevenlabstest.Fake{KeepOmitted: true}
	c := newClient(t, fake, time.Second)
	v := &elevenlabstest.FakeVoice{ID: "mine", Name: "Sam", Description: strings.Repeat("é", 501)}
	fake.Voices(func(all *[]*elevenlabstest.FakeVoice) { *all = append(*all, v) })
	require.NoError(t, c.SetVoiceLabel(t.Context(), key, "mine", "soundoff", "hidden"))
	assert.Equal(t, strings.Repeat("é", 501), v.Description)

	fake.KeepOmitted = false
	require.ErrorIs(t, c.SetVoiceLabel(t.Context(), key, "mine", "soundoff", ""), elevenlabs.ErrDescription)
	v.Description = strings.Repeat("é", 500)
	require.NoError(t, c.SetVoiceLabel(t.Context(), key, "mine", "soundoff", "hidden"))
	assert.Equal(t, strings.Repeat("é", 500), v.Description)
}
