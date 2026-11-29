package elevenlabstest

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestEveryClipDiffers(t *testing.T) {
	assert.NotEqual(t, MP3(1), MP3(2))
	assert.Len(t, MP3(2), len(MP3(1)))
}
