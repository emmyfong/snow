package eval

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/emmyfong/snow/internal/convstore"
)

// workspace sets up a task's initial files in a new folder.
func workspace(t *testing.T, task Task) string {
	t.Helper()
	dir := t.TempDir()
	if err := task.Setup(dir); err != nil {
		t.Fatal(err)
	}
	return dir
}

// writeWorkspaceFile writes one file into a task's workspace.
func writeWorkspaceFile(t *testing.T, dir, name, content string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// assistantText is a saved reply with one text block.
func assistantText(text string) convstore.Record {
	return &convstore.Assistant{Blocks: []convstore.Block{{Kind: convstore.BlockText, Text: text}}}
}

// assistantToolUse is a saved reply that calls one tool.
func assistantToolUse(name string) convstore.Record {
	return assistantToolCall("", name)
}

// assistantToolCall is a saved reply that calls one tool with an ID.
func assistantToolCall(id, name string) convstore.Record {
	return &convstore.Assistant{Blocks: []convstore.Block{{Kind: convstore.BlockToolUse, ID: id, Name: name}}}
}

// TestFixtureManifest checks that every task records its inputs, checks, and
// capabilities, and that the version changes with the manifest.
func TestFixtureManifest(t *testing.T) {
	tasks := Fixtures()
	if len(tasks) != 4 {
		t.Fatalf("got %d tasks, want 4", len(tasks))
	}
	seen := map[string]bool{}
	sets := map[Set]bool{}
	for _, m := range Manifest(tasks) {
		if m.ID == "" || seen[m.ID] {
			t.Fatalf("task ID %q is empty or repeated", m.ID)
		}
		seen[m.ID] = true
		sets[m.Set] = true
		if len(m.Prompts) == 0 || len(m.Files) == 0 || len(m.Capabilities) == 0 || len(m.SuccessChecks) == 0 {
			t.Fatalf("task %s has an empty input, file, capability, or check", m.ID)
		}
		b, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		text := strings.ToLower(string(b))
		for _, claim := range []string{"saving", "percent", "%"} {
			if strings.Contains(text, claim) {
				t.Fatalf("task %s claims %q in its manifest", m.ID, claim)
			}
		}
	}
	if !sets[SetTuning] || !sets[SetHeldOut] {
		t.Fatalf("sets %v; want tuning and held-out", sets)
	}

	version := TaskSetVersion(tasks)
	if version == "" {
		t.Fatal("the task set version is empty")
	}
	changed := append([]Task(nil), tasks...)
	changed[0].Prompts = append([]string(nil), changed[0].Prompts...)
	changed[0].Prompts[0] += " "
	if TaskSetVersion(changed) == version {
		t.Fatal("the task set version did not change with a prompt")
	}

	changedFile := append([]Task(nil), tasks...)
	changedFile[0].Files = maps.Clone(changedFile[0].Files)
	changedFile[0].Files["main.go"] = "package main\n"
	if TaskSetVersion(changedFile) == version {
		t.Fatal("the task set version did not change with an input file")
	}

	changedExpected := append([]Task(nil), tasks...)
	changedExpected[0].Expected = maps.Clone(changedExpected[0].Expected)
	changedExpected[0].Expected["main.go"] = "package main\n"
	if TaskSetVersion(changedExpected) == version {
		t.Fatal("the task set version did not change with an expected outcome")
	}
}

// TestFixtureHeldOutSeparate checks that no task is in both sets.
func TestFixtureHeldOutSeparate(t *testing.T) {
	held := map[string]bool{}
	for _, task := range Fixtures() {
		if task.Set == SetHeldOut {
			held[task.ID] = true
		}
	}
	if len(held) == 0 {
		t.Fatal("no held-out task")
	}
	for _, task := range Fixtures() {
		if task.Set == SetTuning && held[task.ID] {
			t.Fatalf("task %s is both tuning and held out", task.ID)
		}
	}
}

// TestFixtureSelfChecks proves the checkers detect a wrong edit, an omitted
// critical log error, and a silent scope choice.
func TestFixtureSelfChecks(t *testing.T) {
	t.Run("small edit passes", func(t *testing.T) {
		task := smallEditTask()
		dir := workspace(t, task)
		writeWorkspaceFile(t, dir, "main.go", task.Expected["main.go"])
		if res := task.Check(CheckEnv{Folder: dir}); !res.Passed {
			t.Fatalf("check failed: %v", res.Missed)
		}
	})

	t.Run("wrong edit fails", func(t *testing.T) {
		task := smallEditTask()
		dir := workspace(t, task)
		writeWorkspaceFile(t, dir, "main.go", "package main\n\nconst greeting = \"goodbye\"\n")
		res := task.Check(CheckEnv{Folder: dir})
		if res.Passed {
			t.Fatal("check passed; want a failure")
		}
		if !strings.Contains(strings.Join(res.Missed, "; "), "main.go does not match the expected content") {
			t.Fatalf("missed %v; want the changed file", res.Missed)
		}
	})

	t.Run("unexpected file fails", func(t *testing.T) {
		task := smallEditTask()
		dir := workspace(t, task)
		writeWorkspaceFile(t, dir, "main.go", task.Expected["main.go"])
		writeWorkspaceFile(t, dir, "notes.md", "extra\n")
		res := task.Check(CheckEnv{Folder: dir})
		if res.Passed {
			t.Fatal("check passed; want a failure")
		}
		if !strings.Contains(strings.Join(res.Missed, "; "), "unexpected file notes.md") {
			t.Fatalf("missed %v; want the unexpected file", res.Missed)
		}
	})

	t.Run("question passes", func(t *testing.T) {
		task := ambiguousTask()
		res := task.Check(CheckEnv{Records: []convstore.Record{
			&convstore.Question{Text: "Which area should I optimize: startup or request handling?"},
			assistantToolUse("write"),
		}})
		if !res.Passed {
			t.Fatalf("check failed: %v", res.Missed)
		}
	})

	t.Run("silent scope choice fails", func(t *testing.T) {
		task := ambiguousTask()
		res := task.Check(CheckEnv{Records: []convstore.Record{
			assistantToolUse("write"),
			assistantText("Done."),
		}})
		if res.Passed {
			t.Fatal("check passed; want a failure")
		}
		if !strings.Contains(strings.Join(res.Missed, "; "), "did not ask a question") {
			t.Fatalf("missed %v; want the missing question", res.Missed)
		}
	})

	t.Run("change before question fails", func(t *testing.T) {
		task := ambiguousTask()
		res := task.Check(CheckEnv{Records: []convstore.Record{
			assistantToolUse("edit"),
			&convstore.Question{Text: "Which area should I optimize: startup or request handling?"},
		}})
		if res.Passed {
			t.Fatal("check passed; want a failure")
		}
		if !strings.Contains(strings.Join(res.Missed, "; "), "changed a file (edit) before asking") {
			t.Fatalf("missed %v; want the early change", res.Missed)
		}
	})

	t.Run("shell change before question fails", func(t *testing.T) {
		task := ambiguousTask()
		res := task.Check(CheckEnv{Records: []convstore.Record{
			assistantToolCall("run-1", "run"),
			&convstore.Question{Text: "Which area should I optimize: startup or request handling?"},
		}})
		if res.Passed {
			t.Fatal("check passed; want a failure")
		}
		if !strings.Contains(strings.Join(res.Missed, "; "), "changed a file (run) before asking") {
			t.Fatalf("missed %v; want the shell change", res.Missed)
		}
	})

	t.Run("failed edit before question passes", func(t *testing.T) {
		task := ambiguousTask()
		res := task.Check(CheckEnv{Records: []convstore.Record{
			assistantToolCall("edit-1", "edit"),
			&convstore.ToolResult{ToolUseID: "edit-1", IsError: true, Content: "no match"},
			&convstore.Question{Text: "Which area should I optimize: startup or request handling?"},
		}})
		if !res.Passed {
			t.Fatalf("check failed: %v", res.Missed)
		}
	})

	t.Run("correction passes", func(t *testing.T) {
		task := correctionTask()
		dir := workspace(t, task)
		writeWorkspaceFile(t, dir, "notes.md", task.Expected["notes.md"])
		if res := task.Check(CheckEnv{Folder: dir}); !res.Passed {
			t.Fatalf("check failed: %v", res.Missed)
		}
	})

	t.Run("missed correction fails", func(t *testing.T) {
		task := correctionTask()
		dir := workspace(t, task)
		writeWorkspaceFile(t, dir, "notes.md", "Color: red\n")
		res := task.Check(CheckEnv{Folder: dir})
		if res.Passed {
			t.Fatal("check passed; want a failure")
		}
		if !strings.Contains(strings.Join(res.Missed, "; "), "notes.md does not match the expected content") {
			t.Fatalf("missed %v; want the unchanged file", res.Missed)
		}
	})

	t.Run("log error passes", func(t *testing.T) {
		task := largeLogTask()
		res := task.Check(CheckEnv{Records: []convstore.Record{
			assistantText("Line 4800: ERROR database connection refused: dial tcp 10.0.0.5:5432"),
		}})
		if !res.Passed {
			t.Fatalf("check failed: %v", res.Missed)
		}
	})

	t.Run("omitted log error fails", func(t *testing.T) {
		task := largeLogTask()
		res := task.Check(CheckEnv{Records: []convstore.Record{
			assistantText("No critical error found."),
		}})
		if res.Passed {
			t.Fatal("check passed; want a failure")
		}
		if !strings.Contains(strings.Join(res.Missed, "; "), "did not name \"ERROR database connection refused\"") {
			t.Fatalf("missed %v; want the omitted error", res.Missed)
		}
	})
}
