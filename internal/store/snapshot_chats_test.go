package store

import (
	"os"
	"slices"
	"testing"
)

func TestSnapshotChatsRoundTrip(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"recent-chat", "older-chat"}
	if err := st.Save(Snapshot{Name: "work", Chats: want}); err != nil {
		t.Fatal(err)
	}
	got, err := st.Load("work")
	if err != nil || got.Version != Version || !slices.Equal(got.Chats, want) {
		t.Fatalf("loaded %+v, %v; want version %d and chats %v", got, err, Version, want)
	}
}

func TestSnapshotWithoutChatsLoads(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path, err := st.path("work")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"version":2,"name":"work","active":0,"windows":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	snap, err := st.Load("work")
	if err != nil || len(snap.Chats) != 0 {
		t.Fatalf("loaded %+v, %v; want an empty chat history", snap, err)
	}
}
