package elevenlabs_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/fd1x/go-elevenlabs"
	"github.com/fd1x/go-elevenlabs/elevenlabstest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestASampleIsFetchedWithoutTheKey(t *testing.T) {
	fake := &elevenlabstest.Fake{}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	c := elevenlabs.New(srv.URL, time.Second)
	var v *elevenlabstest.FakeVoice
	fake.Voices(func(all *[]*elevenlabstest.FakeVoice) { v = (*all)[1] })
	v.PreviewURL = srv.URL + "/samples/voiceB.mp3"
	audio, err := c.Sample(t.Context(), key, "voiceB")
	require.NoError(t, err)
	assert.Equal(t, elevenlabstest.MP3(1), audio)

	v.PreviewURL = srv.URL + "/v1/models"
	var refused *elevenlabs.StatusError
	_, err = c.Sample(t.Context(), key, "voiceB")
	require.ErrorAs(t, err, &refused)
	assert.Equal(t, http.StatusUnauthorized, refused.Status)
	for _, elsewhere := range []string{
		"", "http://127.0.0.1:1/x.mp3", "https://evil.test/x.mp3", "https://elevenlabs.io.evil.test/x", "https://evilelevenlabs.io/x",
		"http://storage.googleapis.com/eleven-public-prod/x.mp3", "https://storage.googleapis.com/other/x.mp3",
		"https://storage.googleapis.com/eleven-public-prod/../other/x.mp3", "https://a@api.elevenlabs.io/x", "file:///etc/passwd", ":",
	} {
		v.PreviewURL = elsewhere
		_, err = c.Sample(t.Context(), key, "voiceB")
		require.ErrorIs(t, err, elevenlabs.ErrNoSample, elsewhere)
	}
	for _, id := range []string{"nope", "../x"} {
		_, err = c.Sample(t.Context(), key, id)
		require.Error(t, err, id)
	}
}
