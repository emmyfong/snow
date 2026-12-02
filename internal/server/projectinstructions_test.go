package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/emmyfong/snow/internal/clauderuntime"
	"github.com/emmyfong/snow/internal/convstore"
)

func TestContextShowsClaudeInstructionSources(t *testing.T) {
	root, folder := t.TempDir(), t.TempDir()
	connection, err := clauderuntime.CreateConnection(root, "", clauderuntime.Subscription)
	if err != nil {
		t.Fatal(err)
	}
	profile, err := clauderuntime.ProfileFor(root, connection)
	if err != nil {
		t.Fatal(err)
	}
	if err := profile.Prepare(); err != nil {
		t.Fatal(err)
	}
	projectFile := filepath.Join(folder, "CLAUDE.md")
	connectionFile := filepath.Join(profile.ConfigDir, "CLAUDE.md")
	const contents = "metadata only, never in pane state"
	for _, name := range []string{projectFile, connectionFile} {
		if err := os.WriteFile(name, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ctx := sideContext{Folder: folder, ConnectionRoot: root}
	loaded := &convstore.Conversation{Meta: convstore.Meta{Folder: folder, Runtime: &convstore.RuntimeMeta{Kind: "claude-code", Connection: connection.ID}}}
	state := readContextState(ctx, loaded)
	if len(state.Instructions) != 2 || state.Instructions[0].Path != connectionFile ||
		state.Instructions[0].Scope != "user" || state.Instructions[1].Path != projectFile ||
		state.Instructions[1].Scope != "project" || state.Instructions[1].State != "discovered" {
		t.Fatalf("unexpected instruction sources: %+v", state.Instructions)
	}
	if !strings.Contains(state.InstructionNotice, "not loaded") || strings.Contains(state.InstructionNotice, contents) {
		t.Fatalf("unexpected notice: %q", state.InstructionNotice)
	}
	if err := os.Remove(projectFile); err != nil {
		t.Fatal(err)
	}
	if got := readContextState(ctx, loaded); len(got.Instructions) != 1 {
		t.Fatalf("refresh retained a deleted file: %+v", got.Instructions)
	}
	loaded.Meta.Runtime = nil
	if got := readContextState(ctx, loaded); len(got.Instructions) != 0 || got.InstructionNotice != "" {
		t.Fatalf("direct API context got Claude instructions: %+v", got)
	}
}

func TestRestoredSkillsUsesSavedConversation(t *testing.T) {
	root := t.TempDir()
	connection, err := clauderuntime.CreateConnection(root, "", clauderuntime.Subscription)
	if err != nil {
		t.Fatal(err)
	}
	profile, err := clauderuntime.ProfileFor(root, connection)
	if err != nil {
		t.Fatal(err)
	}
	store, err := convstore.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	folder := t.TempDir()
	writer, err := store.Create(convstore.Meta{Folder: folder, Runtime: &convstore.RuntimeMeta{Kind: "claude-code", Connection: connection.ID}})
	if err != nil {
		t.Fatal(err)
	}
	id := writer.ID()
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	ctx := sideContext{Folder: folder, ConnectionRoot: root, Conversation: id, Conversations: store}
	if got := readSkills(ctx); got.Connection != clauderuntime.SkillDir(profile) {
		t.Fatalf("restored pane lost its connection: %+v", got)
	}
}
