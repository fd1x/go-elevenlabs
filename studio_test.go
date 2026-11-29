package elevenlabs_test

import (
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fd1x/go-elevenlabs"
	"github.com/fd1x/go-elevenlabs/elevenlabstest"
)

func TestAStudioProjectIsMadeAndWritten(t *testing.T) {
	fake := &elevenlabstest.Fake{Key: key.Reveal()}
	c := newClient(t, fake, time.Second)
	p, err := c.CreateStudioProject(t.Context(), key, "Mitzi", "voiceA", "")
	require.NoError(t, err)
	fake.Studio(func(projects *[]*elevenlabstest.FakeProject) {
		assert.Equal(t, map[string]string{"name": "Mitzi", "default_title_voice_id": "voiceA",
			"default_paragraph_voice_id": "voiceA", "auto_convert": "false"}, (*projects)[0].Fields)
	})
	list, err := c.StudioProjects(t.Context(), key)
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, p.ID, list[0].ID)

	made, err := c.CreateChapter(t.Context(), key, p.ID, "tag")
	require.NoError(t, err)
	nodes := []elevenlabs.Node{{Type: elevenlabs.TTSNode, Text: "Hello", VoiceID: "voiceA"}}
	written, err := c.UpdateChapter(t.Context(), key, p.ID, made.ID, []elevenlabs.Block{{Nodes: nodes}})
	require.NoError(t, err)
	require.Len(t, written.Blocks, 1)
	assert.NotEmpty(t, written.Blocks[0].ID)
	assert.Equal(t, nodes, written.Blocks[0].Nodes)

	read, err := c.Chapter(t.Context(), key, p.ID, made.ID)
	require.NoError(t, err)
	assert.Equal(t, written, read)
	chapters, err := c.Chapters(t.Context(), key, p.ID)
	require.NoError(t, err)
	require.Len(t, chapters, 1)
	assert.Equal(t, "tag", chapters[0].Name)
}

func TestARefusalCarriesElevenLabsReason(t *testing.T) {
	refuse := func(status int, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
			_, _ = io.WriteString(w, body)
		}
	}
	c := newClient(t, refuse(401, `{"detail":{"message":"missing the permission voices_read"}}`), time.Second)
	_, err := c.Voices(t.Context(), key)
	require.ErrorIs(t, err, elevenlabs.ErrKey)
	require.ErrorContains(t, err, "voices_read")
	_, err = c.StudioProjects(t.Context(), key)
	require.ErrorIs(t, err, elevenlabs.ErrStudio)
	require.ErrorContains(t, err, "voices_read")

	_, err = newClient(t, refuse(403, `{"detail":{"message":"not whitelisted"}}`), time.Second).StudioProjects(t.Context(), key)
	require.ErrorIs(t, err, elevenlabs.ErrStudio)
	require.ErrorContains(t, err, "not whitelisted")

	_, err = newClient(t, refuse(401, `{"detail":{"message":"wrong key `+key.Reveal()+`"}}`), time.Second).Voices(t.Context(), key)
	require.Equal(t, elevenlabs.ErrKey, err)
}

func TestAStudioTimeoutSaysAChangeMayHaveHappened(t *testing.T) {
	slow := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		<-r.Context().Done()
	})
	_, err := newClient(t, slow, 50*time.Millisecond).CreateChapter(t.Context(), key, "p", "tag")
	require.ErrorIs(t, err, elevenlabs.ErrStudioTimeout)
	_, err = newClient(t, slow, 50*time.Millisecond).Chapters(t.Context(), key, "p")
	require.ErrorIs(t, err, elevenlabs.ErrTimeout, "a read changes nothing")
	require.NotErrorIs(t, err, elevenlabs.ErrStudioTimeout)
}
