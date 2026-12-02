package instructions

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

// write creates a file under root, with its parent folders.
func write(t *testing.T, root, name, text string) string {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// paths returns the sources' paths, in order.
func paths(sources []Source) []string {
	var got []string
	for _, s := range sources {
		got = append(got, s.Path)
	}
	return got
}

// TestInstructionSources: the list holds the project and user memory files in
// load order. A file the runtime does not document, such as AGENTS.md, is not
// a source. A source the runtime reports is observed, not discovered.
func TestInstructionSources(t *testing.T) {
	root := t.TempDir()
	project := filepath.Join(root, "project")
	config := filepath.Join(root, "config")

	projectMemory := write(t, project, "CLAUDE.md", "project")
	claudeMemory := write(t, project, ".claude/CLAUDE.md", "claude")
	localMemory := write(t, project, "CLAUDE.local.md", "local")
	rule := write(t, project, ".claude/rules/style.md", "style")
	userMemory := write(t, config, "CLAUDE.md", "user")
	write(t, project, "AGENTS.md", "agents")

	got, err := Sources(Options{Folder: project, ConfigDir: config})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{userMemory, projectMemory, claudeMemory, localMemory, rule}
	if !reflect.DeepEqual(paths(got), want) {
		t.Fatalf("sources %q, want %q", paths(got), want)
	}
	for _, s := range got {
		if s.State != Discovered {
			t.Fatalf("%s state %q, want %q", s.Path, s.State, Discovered)
		}
		if s.Reason != "" {
			t.Fatalf("%s reason %q, want none", s.Path, s.Reason)
		}
	}
	if got[0].Scope != User {
		t.Fatalf("user memory scope %q, want %q", got[0].Scope, User)
	}
	for _, s := range got[1:] {
		if s.Scope != Project {
			t.Fatalf("%s scope %q, want %q", s.Path, s.Scope, Project)
		}
	}

	// The runtime reports one file. That file is observed, and the rest stay
	// discovered.
	got, err = Sources(Options{Folder: project, ConfigDir: config, Observed: []string{projectMemory}})
	if err != nil {
		t.Fatal(err)
	}
	if got[1].State != Observed {
		t.Fatalf("%s state %q, want %q", got[1].Path, got[1].State, Observed)
	}
	if got[2].State != Discovered {
		t.Fatalf("%s state %q, want %q", got[2].Path, got[2].State, Discovered)
	}
}

// TestInstructionSourcesUnavailable: a path that exists but is not a regular
// file is unavailable, with a reason. It is not an error.
func TestInstructionSourcesUnavailable(t *testing.T) {
	project := t.TempDir()
	if err := os.MkdirAll(filepath.Join(project, "CLAUDE.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := Sources(Options{Folder: project})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("%d sources, want 1: %q", len(got), paths(got))
	}
	if got[0].State != Unavailable {
		t.Fatalf("state %q, want %q", got[0].State, Unavailable)
	}
	if !strings.Contains(got[0].Reason, "regular file") {
		t.Fatalf("reason %q, want it to name a regular file", got[0].Reason)
	}
}

// TestInstructionNoDuplicateInjection: Snow never sends a runtime-loaded file
// again. Source holds metadata only, and Sources stats a file without reading
// it, so no content can reach a prompt.
func TestInstructionNoDuplicateInjection(t *testing.T) {
	typ := reflect.TypeOf(Source{})
	for i := range typ.NumField() {
		name := strings.ToLower(typ.Field(i).Name)
		if strings.Contains(name, "content") || strings.Contains(name, "text") {
			t.Fatalf("Source field %q carries content, so a caller could inject it twice", typ.Field(i).Name)
		}
	}

	// A file that Snow cannot read still yields a source, because Sources
	// only stats it. Root can read a 0000 file, and Windows has no mode
	// bits, so those runs skip this half.
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Log("skip the unreadable-file half: root or Windows")
		return
	}
	project := t.TempDir()
	p := write(t, project, "CLAUDE.md", "do not read me")
	if err := os.Chmod(p, 0o000); err != nil {
		t.Fatal(err)
	}
	got, err := Sources(Options{Folder: project})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].State != Discovered {
		t.Fatalf("sources %+v, want one discovered source", got)
	}
}

// TestInstructionScopeChanged: a different folder gives different sources,
// and a changed file gives a changed size or time.
func TestInstructionScopeChanged(t *testing.T) {
	root := t.TempDir()
	one := filepath.Join(root, "one")
	two := filepath.Join(root, "two")
	write(t, one, "CLAUDE.md", "one")
	write(t, two, "CLAUDE.md", "two")

	first, err := Sources(Options{Folder: one})
	if err != nil {
		t.Fatal(err)
	}
	second, err := Sources(Options{Folder: two})
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 1 || len(second) != 1 || first[0].Path == second[0].Path {
		t.Fatalf("folders one and two gave %q and %q", paths(first), paths(second))
	}

	// A file update changes the size or the time.
	before := first[0]
	time.Sleep(10 * time.Millisecond)
	write(t, one, "CLAUDE.md", "one and more")
	after, err := Sources(Options{Folder: one})
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != 1 {
		t.Fatalf("%d sources, want 1", len(after))
	}
	if after[0].Size == before.Size && after[0].ModTime.Equal(before.ModTime) {
		t.Fatalf("a changed file kept size %d and time %v", before.Size, before.ModTime)
	}

	// A new source appears.
	write(t, one, ".claude/rules/style.md", "style")
	withRule, err := Sources(Options{Folder: one})
	if err != nil {
		t.Fatal(err)
	}
	if len(withRule) != 2 {
		t.Fatalf("%d sources, want 2: %q", len(withRule), paths(withRule))
	}
}
