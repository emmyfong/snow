package convstore

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestRuntimeHistoryKeepsBackendIdentity(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w, err := store.Create(Meta{Folder: t.TempDir(), Model: "claude-code/default", Runtime: &RuntimeMeta{Kind: "claude-code", Connection: "selected"}})
	if err != nil {
		t.Fatal(err)
	}
	id := w.ID()
	if err := w.AppendRuntime([]RuntimeEvent{
		{Session: "backend-1", User: "Keep the original prompt", Display: json.RawMessage(`{"kind":"turn-started"}`)},
		{Session: "backend-1", Display: json.RawMessage(`{"kind":"text","text":"partial reply"}`)},
	}); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.Load(id)
	if err != nil || loaded.Meta.Runtime == nil || loaded.Meta.Runtime.Connection != "selected" {
		t.Fatalf("lost runtime binding: %v", err)
	}
	var events []*RuntimeEvent
	for _, record := range loaded.Records {
		if event, ok := record.(*RuntimeEvent); ok {
			events = append(events, event)
		}
	}
	if len(events) != 2 || events[1].Session != "backend-1" {
		t.Fatalf("backend identity/events changed: %+v", events)
	}
	entries, err := store.ListAll()
	if err != nil || len(entries) != 1 || entries[0].Turns != 1 || entries[0].Title != "Keep the original prompt" {
		t.Fatalf("runtime history index: %+v, %v", entries, err)
	}
}

func TestRuntimeAssociationRoundTrip(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w, err := store.Create(Meta{Folder: t.TempDir(), Model: "claude-code/default",
		Runtime: &RuntimeMeta{Kind: "claude-code", Connection: "selected"}})
	if err != nil {
		t.Fatal(err)
	}
	id := w.ID()
	at := time.Date(2026, time.November, 21, 10, 0, 0, 0, time.UTC)
	state := &TaskState{At: at, Intent: "original request", Pending: []string{"question"}, Turns: 2, Outcome: "interrupted"}
	if err := w.Append(state); err != nil {
		t.Fatal(err)
	}
	if err := w.Append(&RuntimeSession{At: at, Version: "2.1.312", Session: "session-1"}); err != nil {
		t.Fatal(err)
	}
	if err := w.Append(&RuntimeSession{At: at.Add(time.Second), Session: "opaque-session-2"}); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.Load(id)
	if err != nil {
		t.Fatal(err)
	}
	gotState := loaded.LastTaskState()
	if gotState == nil || gotState.Intent != state.Intent || gotState.Turns != state.Turns ||
		gotState.Outcome != state.Outcome || len(gotState.Pending) != 1 || gotState.Pending[0] != "question" {
		t.Fatalf("task state = %+v, want %+v", gotState, state)
	}
	gotSession := loaded.LastRuntimeSession()
	if gotSession == nil || gotSession.Session != "opaque-session-2" || gotSession.Version != "" {
		t.Fatalf("runtime session = %+v, want latest opaque session with empty version", gotSession)
	}
	gotState.Pending[0] = "changed"
	if loaded.LastTaskState().Pending[0] != "question" {
		t.Fatal("LastTaskState exposed its stored Pending slice")
	}
}

func TestRuntimeStatePartialWrite(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w, err := store.Create(Meta{Folder: t.TempDir(), Model: "claude-code/default",
		Runtime: &RuntimeMeta{Kind: "claude-code", Connection: "selected"}})
	if err != nil {
		t.Fatal(err)
	}
	id := w.ID()
	if err := w.Append(&TaskState{Intent: "last complete", Turns: 1}); err != nil {
		t.Fatal(err)
	}
	if err := w.Append(&TaskState{Intent: "torn update", Turns: 2}); err != nil {
		t.Fatal(err)
	}
	path := w.Path()
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data[:len(data)-3], 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.Load(id)
	if err != nil {
		t.Fatal(err)
	}
	if got := loaded.LastTaskState(); got == nil || got.Intent != "last complete" || got.Turns != 1 {
		t.Fatalf("task state after torn update = %+v", got)
	}
	if len(loaded.Problems) != 1 || !loaded.Problems[0].Torn {
		t.Fatalf("problems = %+v, want one torn final record", loaded.Problems)
	}
}
