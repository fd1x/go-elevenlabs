package elevenlabs

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testKey = "sk_10123456789abcdef_tail"

func TestAKeyNeverPrints(t *testing.T) {
	k := NewKey(testKey)
	var log bytes.Buffer
	slog.New(slog.NewJSONHandler(&log, nil)).Info("x", "key", k, "in", struct{ K Key }{k})
	j, err := json.Marshal(map[string]any{"k": k})
	require.NoError(t, err)
	assert.NotContains(t, log.String()+string(j)+fmt.Sprintf("%v %+v %#v %s", k, k, k, k), testKey)
	assert.Equal(t, "sk_1...tail", k.Sanitized())
	assert.Equal(t, redacted, NewKey("sk_1-short").Sanitized())
	assert.Equal(t, redacted, Key{}.Sanitized())
}

func TestParseKeyNeverEchoes(t *testing.T) {
	for _, bad := range []string{"", "short", testKey[:minKeyLen-1], "with space " + testKey, "line\nbreak" + testKey, strings.Repeat("a", 257)} {
		_, err := ParseKey(bad)
		require.Equal(t, ErrKeyShape, err)
	}
	_, err := ParseKey(testKey[:minKeyLen])
	require.NoError(t, err)
}
