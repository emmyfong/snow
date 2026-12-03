package client

import (
	"testing"
	"time"
)

func TestFlushOutboxIsBounded(t *testing.T) {
	stuck := make(chan struct{})
	start := time.Now()
	if flushOutbox(stuck, 20*time.Millisecond) {
		t.Fatal("reported a flush while the sender was still blocked")
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("flush waited %v for a blocked sender", elapsed)
	}
	done := make(chan struct{})
	close(done)
	if !flushOutbox(done, time.Second) {
		t.Fatal("did not report a flush after the sender finished")
	}
}
