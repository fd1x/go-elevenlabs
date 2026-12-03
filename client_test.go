package elevenlabs_test

import (
	"context"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fd1x/go-elevenlabs"
	"github.com/fd1x/go-elevenlabs/elevenlabstest"
)

var key = elevenlabs.NewKey("sk_0123456789abcdef_tail")

func newClient(t *testing.T, h http.Handler, timeout time.Duration) *elevenlabs.Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return elevenlabs.New(srv.URL, timeout)
}

var request = elevenlabs.Request{VoiceID: "voiceA", ModelID: "eleven_multilingual_v2", Text: "Mjam <3", Seed: 7}

func TestGenerateSendsTheDocumentedRequest(t *testing.T) {
	fake := &elevenlabstest.Fake{Key: key.Reveal()}
	c := newClient(t, fake, time.Second)
	half := 0.5
	r := request
	r.Settings = &elevenlabs.VoiceSettings{Stability: &half}

	speech, err := c.Generate(t.Context(), key, r)

	require.NoError(t, err)
	assert.Equal(t, elevenlabs.Speech{Audio: elevenlabstest.MP3(1), HistoryItemID: "history-000001", RequestID: "request-000001"}, speech)
	require.Len(t, fake.Calls(), 1)
	call := fake.Calls()[0]
	assert.Equal(t, "/v1/text-to-speech/voiceA", call.Path)
	assert.Equal(t, "output_format=mp3_44100_128", call.Query)
	assert.Equal(t, map[string]any{"text": "Mjam <3", "model_id": "eleven_multilingual_v2", "seed": 7.0,
		"voice_settings": map[string]any{"stability": 0.5}}, call.Body)
}

func TestGenerateAsksForTheFormat(t *testing.T) {
	fake := &elevenlabstest.Fake{Key: key.Reveal()}
	c := newClient(t, fake, time.Second)
	r := request
	for _, r.OutputFormat = range elevenlabs.MP3Formats() {
		_, err := c.Generate(t.Context(), key, r)
		require.NoError(t, err)
		calls := fake.Calls()
		assert.Equal(t, "output_format="+r.OutputFormat, calls[len(calls)-1].Query)
	}
	sent := len(fake.Calls())
	for _, r.OutputFormat = range []string{"pcm_44100", "mp3_44100_192&x=y"} {
		_, err := c.Generate(t.Context(), key, r)
		require.Error(t, err)
	}
	assert.Len(t, fake.Calls(), sent, "a bad format is not sent")
}

func TestAnIDThatIsNoneIsLeftOut(t *testing.T) {
	for _, id := range []string{"", "../x", "a b", strings.Repeat("a", 65), key.Reveal()} {
		speech, err := newClient(t, &elevenlabstest.Fake{Respond: func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("history-item-id", id)
			w.Header().Set("request-id", id)
			_, _ = w.Write(elevenlabstest.MP3(1))
		}}, time.Second).Generate(t.Context(), key, request)
		require.NoError(t, err, id)
		assert.Equal(t, elevenlabs.Speech{Audio: elevenlabstest.MP3(1)}, speech, id)
	}
}

func TestGenerateRefusesABadVoiceWithoutCalling(t *testing.T) {
	fake := &elevenlabstest.Fake{}
	c := newClient(t, fake, time.Second)
	for _, id := range []string{"", "../models", "a/b", "a?x", "a%2fb"} {
		r := request
		r.VoiceID = id
		_, err := c.Generate(t.Context(), key, r)
		require.Error(t, err, id)
	}
	assert.Empty(t, fake.Calls())
}

func TestGenerateErrors(t *testing.T) {
	t.Cleanup(elevenlabs.SetRetryPause(time.Millisecond))
	answer := func(status int, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
			_, _ = io.WriteString(w, body)
		}
	}
	for name, tc := range map[string]struct {
		h       http.HandlerFunc
		is      error
		message string
	}{
		"refused key":       {answer(401, `{"detail":{"message":"nope"}}`), elevenlabs.ErrKey, ""},
		"message":           {answer(429, `{"detail":{"status":"quota_exceeded","message":"Quota  used\nup"}}`), nil, "ElevenLabs answered 429: Quota used up"},
		"validation list":   {answer(422, `{"detail":[{"loc":["body","text"],"msg":"too long","type":"x"}]}`), nil, "ElevenLabs answered 422: too long"},
		"text":              {answer(400, `{"detail":"bad"}`), nil, "ElevenLabs answered 400: bad"},
		"not JSON":          {answer(503, `<html>`), nil, "ElevenLabs answered 503"},
		"key quoted":        {answer(400, `{"detail":"wrong key sk_0123456789abcdef_tail"}`), nil, "ElevenLabs answered 400"},
		"part of it quoted": {answer(400, `{"detail":"wrong key ...cdef_tail"}`), nil, "ElevenLabs answered 400"},
		"not audio":         {answer(200, `{"audio":""}`), elevenlabs.ErrAudio, ""},
		"empty":             {answer(200, ``), elevenlabs.ErrAudio, ""},
		"too large": {func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write(append([]byte("ID3"), make([]byte, elevenlabs.MaxAudioBytes)...))
		}, elevenlabs.ErrAudio, ""},
		"cut short": {func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "1000")
			_, _ = io.WriteString(w, "ID3")
		}, io.ErrUnexpectedEOF, ""},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := newClient(t, &elevenlabstest.Fake{Respond: tc.h}, 5*time.Second).Generate(t.Context(), key, request)
			require.Error(t, err)
			if tc.is != nil {
				require.ErrorIs(t, err, tc.is)
			}
			if tc.message != "" {
				require.EqualError(t, err, tc.message)
			}
			assert.NotContains(t, err.Error(), "cdef_tail")
		})
	}
}

func TestATimeoutIsNamed(t *testing.T) {
	t.Cleanup(elevenlabs.SetRetryPause(time.Millisecond))
	c := newClient(t, &elevenlabstest.Fake{Delay: time.Minute}, 50*time.Millisecond)
	_, err := c.Generate(context.Background(), key, request)
	require.ErrorIs(t, err, elevenlabs.ErrTimeout)
}

func TestARedirectNeverCarriesTheKeyElsewhere(t *testing.T) {
	reached := false
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	t.Cleanup(other.Close)
	c := newClient(t, http.RedirectHandler(other.URL, http.StatusTemporaryRedirect), time.Second)
	_, err := c.Generate(t.Context(), key, request)
	var status *elevenlabs.StatusError
	require.ErrorAs(t, err, &status)
	assert.False(t, reached)
}

func TestVoicesFollowsPagesAndModelsKeepsSpeakers(t *testing.T) {
	c := newClient(t, &elevenlabstest.Fake{}, time.Second)
	voices, err := c.Voices(t.Context(), key)
	require.NoError(t, err)
	assert.Equal(t, []elevenlabs.Voice{{ID: "voiceA", Name: "Anna", Category: "premade"}, {ID: "voiceB", Name: "Ben & Co"}}, voices)
	models, err := c.Models(t.Context(), key)
	require.NoError(t, err)
	assert.Equal(t, []elevenlabs.Model{{ID: "eleven_v4", Name: "Eleven v4"}, {ID: "eleven_multilingual_v2", Name: "Multilingual v2", Style: true, SpeakerBoost: true}}, models)
}

func TestVoiceSettingsRanges(t *testing.T) {
	nan, two := math.NaN(), 2.0
	require.Error(t, elevenlabs.VoiceSettings{Stability: &nan}.Validate())
	require.Error(t, elevenlabs.VoiceSettings{Style: &two}.Validate())
	require.NoError(t, elevenlabs.VoiceSettings{Speed: &two}.Validate())
}

func TestGenerateRefusesSettingsOutOfRange(t *testing.T) {
	fake := &elevenlabstest.Fake{}
	bad := request
	high := 2.0
	bad.Settings = &elevenlabs.VoiceSettings{Stability: &high}
	_, err := newClient(t, fake, time.Second).Generate(t.Context(), key, bad)
	require.ErrorContains(t, err, "stability")
	require.Empty(t, fake.Calls())
}

func TestAnUnreachableServerIsAnError(t *testing.T) {
	t.Cleanup(elevenlabs.SetRetryPause(time.Millisecond))
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	_, err := elevenlabs.New(srv.URL, time.Second).Generate(t.Context(), key, request)
	require.Error(t, err)
	require.NotErrorIs(t, err, elevenlabs.ErrTimeout)
	require.ErrorIs(t, err, elevenlabs.ErrUnreachable)
}

func TestGenerateRetriesOnceOnlyWhatMayPass(t *testing.T) {
	t.Cleanup(elevenlabs.SetRetryPause(time.Millisecond))
	for name, tc := range map[string]struct {
		statuses []int
		calls    int32
		ok       bool
	}{
		"server error, then audio": {[]int{503, 200}, 2, true},
		"server error twice":       {[]int{500, 502}, 2, false},
		"refusal":                  {[]int{400}, 1, false},
		"quota":                    {[]int{429}, 1, false},
		"key":                      {[]int{401}, 1, false},
		"not 5xx":                  {[]int{600}, 1, false},
	} {
		t.Run(name, func(t *testing.T) {
			var calls atomic.Int32
			c := newClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				n := calls.Add(1)
				status := tc.statuses[min(int(n), len(tc.statuses))-1]
				w.WriteHeader(status)
				if status == http.StatusOK {
					_, _ = io.WriteString(w, "ID3 audio")
				}
			}), time.Second)
			speech, err := c.Generate(t.Context(), key, request)
			assert.Equal(t, tc.calls, calls.Load())
			if tc.ok {
				require.NoError(t, err)
				assert.Equal(t, []byte("ID3 audio"), speech.Audio)
				return
			}
			require.Error(t, err)
		})
	}
}

func TestGenerateRetriesATimeoutOnce(t *testing.T) {
	t.Cleanup(elevenlabs.SetRetryPause(time.Millisecond))
	var calls atomic.Int32
	c := newClient(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		calls.Add(1)
		time.Sleep(200 * time.Millisecond)
	}), 50*time.Millisecond)
	_, err := c.Generate(t.Context(), key, request)
	require.ErrorIs(t, err, elevenlabs.ErrTimeout)
	assert.Equal(t, int32(2), calls.Load())
}

func TestGenerateDoesNotRetryOnceTheCallerGaveUp(t *testing.T) {
	t.Cleanup(elevenlabs.SetRetryPause(time.Minute))
	var calls atomic.Int32
	c := newClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}), time.Second)
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	_, err := c.Generate(ctx, key, request)
	require.Error(t, err)
	assert.Equal(t, int32(1), calls.Load(), "the pause outlasts the caller")
}

func TestGenerateRetriesADroppedConnectionAndSucceeds(t *testing.T) {
	t.Cleanup(elevenlabs.SetRetryPause(time.Millisecond))
	var calls atomic.Int32
	c := newClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			if conn, _, err := http.NewResponseController(w).Hijack(); assert.NoError(t, err) {
				_ = conn.Close()
			}
			return
		}
		_, _ = io.WriteString(w, "ID3 audio")
	}), time.Second)
	speech, err := c.Generate(t.Context(), key, request)
	require.NoError(t, err)
	assert.Equal(t, []byte("ID3 audio"), speech.Audio)
	assert.Equal(t, int32(2), calls.Load())
}

func TestGenerateDoesNotRetryAnAnswerCutShort(t *testing.T) {
	t.Cleanup(elevenlabs.SetRetryPause(time.Millisecond))
	var calls atomic.Int32
	c := newClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Length", "1000")
		_, _ = io.WriteString(w, "ID3")
	}), time.Second)
	_, err := c.Generate(t.Context(), key, request)
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
	assert.Equal(t, int32(1), calls.Load(), "the generation was made")
}
