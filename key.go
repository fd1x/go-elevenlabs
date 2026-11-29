package elevenlabs

import (
	"errors"
	"log/slog"
	"regexp"
)

// Key is an API key that prints, logs and encodes as a placeholder.
type Key struct{ value string }

// NewKey wraps an API key without checking it.
func NewKey(v string) Key { return Key{v} }

// Reveal returns the key itself.
func (k Key) Reveal() string { return k.value }

// Sanitized is the part that may be shown: sk_1...Zq9x.
func (k Key) Sanitized() string {
	if len(k.value) < minKeyLen {
		return redacted
	}
	return k.value[:4] + "..." + k.value[len(k.value)-4:]
}

const redacted = "[redacted]"

// String implements fmt.Stringer.
func (k Key) String() string { return redacted }

// GoString implements fmt.GoStringer.
func (k Key) GoString() string { return redacted }

// LogValue implements slog.LogValuer.
func (k Key) LogValue() slog.Value { return slog.StringValue(redacted) }

// MarshalJSON implements json.Marshaler.
func (k Key) MarshalJSON() ([]byte, error) { return []byte(`"` + redacted + `"`), nil }

// minKeyLen keeps the eight characters Sanitized shows a small part of a key.
const minKeyLen = 24

// ErrKeyShape is returned for a value that cannot be an API key. It never
// carries the value.
var ErrKeyShape = errors.New("an API key is 24 to 256 letters, digits, dashes or underscores")

var keyShape = regexp.MustCompile(`^[A-Za-z0-9_-]{24,256}$`)

// ParseKey checks a key's shape.
func ParseKey(v string) (Key, error) {
	if !keyShape.MatchString(v) {
		return Key{}, ErrKeyShape
	}
	return Key{v}, nil
}
