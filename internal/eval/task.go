package eval

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/emmyfong/snow/internal/convstore"
)

// Set names the fixture set a task belongs to.
type Set string

const (
	// SetTuning holds tasks used while developing a context policy.
	SetTuning Set = "tuning"
	// SetHeldOut holds tasks kept out of tuning so a policy cannot fit them.
	SetHeldOut Set = "held-out"
)

// Task is one representative task: its inputs, its initial workspace, and
// an independent check of the outcome.
type Task struct {
	ID            string
	Set           Set
	Prompts       []string          // the user messages, in order; later ones correct the first
	Files         map[string]string // the initial workspace, by relative path
	Expected      map[string]string // the files the outcome must leave, by relative path
	Capabilities  []string          // the Snow tools or runtime features the task needs
	SuccessChecks []string          // what the checker proves, in plain words
	Check         func(CheckEnv) CheckResult
}

// CheckEnv is what a checker may inspect. It never includes the model's own
// claim of success.
type CheckEnv struct {
	Folder  string
	Records []convstore.Record
}

// CheckResult is a checker's verdict. Missed names each failed constraint.
type CheckResult struct {
	Passed bool
	Missed []string
	Notes  []string
}

// TaskManifest is the data a task records: inputs, checks, and required
// capabilities. It claims no measured savings.
type TaskManifest struct {
	ID            string   `json:"id"`
	Set           Set      `json:"set"`
	Prompts       []string `json:"prompts"`
	Files         []string `json:"files"`
	Capabilities  []string `json:"capabilities"`
	SuccessChecks []string `json:"success_checks"`
}

// Manifest returns the manifest of tasks, sorted by ID.
func Manifest(tasks []Task) []TaskManifest {
	out := make([]TaskManifest, 0, len(tasks))
	for _, t := range tasks {
		files := make([]string, 0, len(t.Files))
		for name := range t.Files {
			files = append(files, name)
		}
		slices.Sort(files)
		out = append(out, TaskManifest{
			ID:            t.ID,
			Set:           t.Set,
			Prompts:       slices.Clone(t.Prompts),
			Files:         files,
			Capabilities:  slices.Clone(t.Capabilities),
			SuccessChecks: slices.Clone(t.SuccessChecks),
		})
	}
	slices.SortFunc(out, func(a, b TaskManifest) int {
		return cmp.Compare(a.ID, b.ID)
	})
	return out
}

// TaskSetVersion returns a stable short hash of the task inputs and checks.
// A change to a prompt, a file, an expected outcome, or a check changes the
// version.
func TaskSetVersion(tasks []Task) string {
	sorted := slices.Clone(tasks)
	slices.SortFunc(sorted, func(a, b Task) int {
		return cmp.Compare(a.ID, b.ID)
	})
	h := sha256.New()
	for _, t := range sorted {
		// The separator is a byte no manifest field contains.
		_, _ = fmt.Fprintf(h, "%s\x00%s\x00%s\x00", t.ID, t.Set, strings.Join(t.Prompts, "\x01"))
		writeFiles(h, t.Files)
		writeFiles(h, t.Expected)
		_, _ = fmt.Fprintf(h, "%s\x00%s\x00", strings.Join(t.Capabilities, "\x01"),
			strings.Join(t.SuccessChecks, "\x01"))
	}
	return hex.EncodeToString(h.Sum(nil)[:6])
}

// writeFiles writes a sorted file map into the version hash.
func writeFiles(h io.Writer, files map[string]string) {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		_, _ = fmt.Fprintf(h, "%s\x00%s\x00", name, files[name])
	}
}

// Setup writes the task's initial files into dir.
func (t Task) Setup(dir string) error {
	for name, content := range t.Files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return fmt.Errorf("set up %s: %w", name, err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			return fmt.Errorf("set up %s: %w", name, err)
		}
	}
	return nil
}
