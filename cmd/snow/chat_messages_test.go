package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestOpenMessagesKeepsDamagedLogAside: a damaged message log is moved
// aside, and chat still gets an empty log.
func TestOpenMessagesKeepsDamagedLogAside(t *testing.T) {
	path := filepath.Join(t.TempDir(), "messages.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := openMessages(path)
	if err != nil {
		t.Fatalf("openMessages = %v, want an empty log", err)
	}
	if store == nil || len(store.Messages()) != 0 {
		t.Fatalf("store = %v, want an empty log", store)
	}
	if _, err := os.Stat(path + ".bad"); err != nil {
		t.Fatalf("the damaged file was not kept aside: %v", err)
	}
}
