package elevenlabs_test

import (
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/fd1x/go-elevenlabs"
	"github.com/fd1x/go-elevenlabs/elevenlabstest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTheSubscriptionIsRead(t *testing.T) {
	fake := &elevenlabstest.Fake{}
	c := newClient(t, fake, time.Second)
	got, err := c.Subscription(t.Context(), key)
	require.NoError(t, err)
	assert.Equal(t, elevenlabs.Subscription{Tier: "creator", Used: 12345, Limit: 100000, Resets: time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)}, got)

	fake.NoSubscription = true
	_, err = c.Subscription(t.Context(), key)
	require.ErrorIs(t, err, elevenlabs.ErrKey)
	require.ErrorContains(t, err, "user_read")

	for body, ok := range map[string]bool{`{}`: false, `{"tier":"free","character_count":1}`: false, `{"character_count":0,"character_limit":0}`: false, `[]`: false,
		`{"tier":"","character_count":0,"character_limit":0,"next_character_count_reset_unix":null}`: true} {
		c = newClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, body) }), time.Second)
		got, err = c.Subscription(t.Context(), key)
		assert.Equal(t, ok, err == nil, body)
		assert.Zero(t, got, body)
	}
}
