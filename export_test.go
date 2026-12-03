package elevenlabs

import "time"

// SetRetryPause shortens the wait before a retry for a test.
func SetRetryPause(d time.Duration) (restore func()) {
	was := retryPause
	retryPause = d
	return func() { retryPause = was }
}
