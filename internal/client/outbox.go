package client

import "time"

// outboxFlushTimeout bounds how long quitting waits for queued messages. A
// server that stops reading must not hold the terminal open.
const outboxFlushTimeout = 3 * time.Second

// flushOutbox waits until the sender closes done, or until limit passes. It
// reports whether the queue was flushed in time.
func flushOutbox(done <-chan struct{}, limit time.Duration) bool {
	timer := time.NewTimer(limit)
	defer timer.Stop()
	select {
	case <-done:
		return true
	case <-timer.C:
		return false
	}
}
