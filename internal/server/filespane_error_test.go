package server

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/emmyfong/snow/internal/gittest"
	"github.com/emmyfong/snow/pkg/api"
)

func TestFilesReadErrorSource(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing")
	_, want := os.ReadDir(missing)
	w := filesWorker{root: dir, osRoot: missing, expanded: map[string]bool{"": true}}
	st := w.read(context.Background())
	if !st.ReadError || st.Error != want.Error() {
		t.Fatalf("read error = %q, read source = %t, want %q and true", st.Error, st.ReadError, want)
	}
}

func TestFilesGitErrorSource(t *testing.T) {
	dir := t.TempDir()
	gittest.Repo(t, dir)
	if err := os.Remove(filepath.Join(dir, "a.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git", "index"), []byte("broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	w := filesWorker{root: dir, osRoot: dir, expanded: map[string]bool{"": true}}
	st := w.read(context.Background())
	if st.ReadError || !strings.Contains(st.Error, "index") || len(entryNames(st, "")) != 0 || !hasFolder(st, "") {
		t.Fatalf("empty readable folder with Git failure = %+v", st)
	}
}

func TestFilesErrorSourceSurvivesPollingAndActions(t *testing.T) {
	oldPoll := filesPoll
	filesPoll = 10 * time.Millisecond
	t.Cleanup(func() { filesPoll = oldPoll })
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing")
	type update struct {
		st   api.FilesState
		done bool
	}
	updates := make(chan update)
	jobs := make(chan filesJob)
	w := filesWorker{
		root: dir, osRoot: missing, expanded: map[string]bool{"": true},
		apply: func(st api.FilesState, done bool) {
			select {
			case updates <- update{st: st, done: done}:
			case <-ctx.Done():
			}
		},
	}
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		w.run(ctx, jobs)
	}()
	t.Cleanup(func() { cancel(); <-finished })
	next := func() update {
		t.Helper()
		select {
		case u := <-updates:
			return u
		case <-ctx.Done():
			t.Fatal("no files update before deadline")
			return update{}
		}
	}
	first := next()
	if !first.st.ReadError || first.st.Error == "" {
		t.Fatalf("initial read failure = %+v", first.st)
	}
	if err := os.Mkdir(missing, 0o755); err != nil {
		t.Fatal(err)
	}
	sticky := next()
	if sticky.done || !hasFolder(sticky.st, "") || sticky.st.Error != first.st.Error || !sticky.st.ReadError {
		t.Fatalf("successful poll lost sticky read failure: %+v", sticky)
	}
	send := func(j filesJob) {
		t.Helper()
		select {
		case jobs <- j:
		case <-ctx.Done():
			t.Fatal("files worker stopped before action")
		}
	}
	send(filesJob{action: api.FilesActCollapse})
	action := next()
	if !action.done || action.st.Error != "the root folder stays open" || action.st.ReadError {
		t.Fatalf("action did not replace read-error source: %+v", action)
	}
	// A poll publishes only changed states. Creating a file forces the next
	// successful poll to publish the sticky action error too.
	if err := os.WriteFile(filepath.Join(missing, "new.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	sticky = next()
	if sticky.done || sticky.st.Error != action.st.Error || sticky.st.ReadError {
		t.Fatalf("poll changed action-error source: %+v", sticky)
	}
	send(filesJob{action: api.FilesActRefresh})
	refreshed := next()
	if !refreshed.done || refreshed.st.Error != "" || refreshed.st.ReadError {
		t.Fatalf("refresh did not clear error and source: %+v", refreshed)
	}
}
