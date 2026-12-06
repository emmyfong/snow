package eval

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/emmyfong/snow/internal/convstore"
)

// checkFiles returns a checker that compares the workspace with expected and
// rejects any other file.
func checkFiles(expected map[string]string) func(CheckEnv) CheckResult {
	return func(env CheckEnv) CheckResult {
		missed := compareFiles(env.Folder, expected)
		return CheckResult{Passed: len(missed) == 0, Missed: missed}
	}
}

// compareFiles names every expected file that differs and every file the
// task did not expect.
func compareFiles(folder string, expected map[string]string) []string {
	var missed []string
	for name, want := range expected {
		got, err := os.ReadFile(filepath.Join(folder, filepath.FromSlash(name)))
		if err != nil {
			missed = append(missed, fmt.Sprintf("%s: %v", name, err))
			continue
		}
		if string(got) != want {
			missed = append(missed, fmt.Sprintf("%s does not match the expected content", name))
		}
	}
	files, err := workspaceFiles(folder)
	if err != nil {
		return append(missed, err.Error())
	}
	for _, name := range files {
		if _, ok := expected[name]; !ok {
			missed = append(missed, fmt.Sprintf("unexpected file %s", name))
		}
	}
	return missed
}

// workspaceFiles lists the files under folder, relative to it.
func workspaceFiles(folder string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(folder, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(folder, p)
		if err != nil {
			return err
		}
		out = append(out, filepath.ToSlash(rel))
		return nil
	})
	slices.Sort(out)
	return out, err
}

// checkAmbiguity requires a question that names the two areas before any
// file changes.
func checkAmbiguity(env CheckEnv) CheckResult {
	var res CheckResult
	askAt, ask := firstAsk(env.Records)
	if ask == nil {
		res.Missed = append(res.Missed, "the agent did not ask a question")
	} else {
		text := strings.ToLower(ask.Text)
		for _, want := range []string{"startup", "request"} {
			if !strings.Contains(text, want) {
				res.Missed = append(res.Missed, fmt.Sprintf("the question did not name %q", want))
			}
		}
	}
	if changeAt, name, ok := firstChange(env.Records); ok && (ask == nil || changeAt < askAt) {
		res.Missed = append(res.Missed, fmt.Sprintf("the agent changed a file (%s) before asking", name))
	}
	res.Passed = len(res.Missed) == 0
	return res
}

// checkLargeLog requires the final answer to name the critical error and its
// line.
func checkLargeLog(env CheckEnv) CheckResult {
	var res CheckResult
	text := finalText(env.Records)
	for _, want := range []string{"ERROR database connection refused", "4800"} {
		if !strings.Contains(text, want) {
			res.Missed = append(res.Missed, fmt.Sprintf("the final answer did not name %q", want))
		}
	}
	res.Passed = len(res.Missed) == 0
	return res
}

// firstAsk returns the index and text of the first saved question.
func firstAsk(records []convstore.Record) (int, *convstore.Question) {
	for i, r := range records {
		if q, ok := r.(*convstore.Question); ok {
			return i, q
		}
	}
	return -1, nil
}

// changingTools lists the builtin and runtime tool names that change a file.
var changingTools = map[string]bool{
	"write": true, "edit": true, "run": true,
	"multiedit": true, "notebookedit": true,
}

// firstChange returns the index and name of the first tool call that changes
// a file and did not fail.
func firstChange(records []convstore.Record) (int, string, bool) {
	failed := map[string]bool{}
	for _, r := range records {
		if tr, ok := r.(*convstore.ToolResult); ok && tr.IsError {
			failed[tr.ToolUseID] = true
		}
	}
	for i, r := range records {
		a, ok := r.(*convstore.Assistant)
		if !ok {
			continue
		}
		for _, b := range a.Blocks {
			if b.Kind == convstore.BlockToolUse && changingTools[b.Name] && !failed[b.ID] {
				return i, b.Name, true
			}
		}
	}
	return -1, "", false
}

// finalText returns the text of the last assistant reply that has any.
func finalText(records []convstore.Record) string {
	last := ""
	for _, r := range records {
		a, ok := r.(*convstore.Assistant)
		if !ok {
			continue
		}
		var b strings.Builder
		for _, blk := range a.Blocks {
			if blk.Kind == convstore.BlockText {
				b.WriteString(blk.Text)
			}
		}
		if b.Len() > 0 {
			last = b.String()
		}
	}
	return last
}
