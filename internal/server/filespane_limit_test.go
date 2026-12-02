package server

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/emmyfong/snow/internal/gittest"
	"github.com/emmyfong/snow/pkg/api"
)

func TestFilesLimitIncludesDeletedEntries(t *testing.T) {
	dir := t.TempDir()
	gittest.Repo(t, dir)
	for i := range api.MaxFilesEntries {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("f%04d.txt", i)), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gittest.Run(t, dir, "add", ".")
	gittest.Run(t, dir, "commit", "-q", "-m", "many files")
	if err := os.Remove(filepath.Join(dir, "a.txt")); err != nil {
		t.Fatal(err)
	}
	w := filesWorker{root: dir, osRoot: dir, expanded: map[string]bool{"": true}}
	for _, extra := range []int{0, 3} {
		t.Run(fmt.Sprintf("%d live overflow entries", extra), func(t *testing.T) {
			for i := range extra {
				if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("z%04d.txt", i)), nil, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			st := w.read(context.Background())
			if err := st.Validate(); err != nil {
				t.Errorf("read state is invalid: %v", err)
			}
			if len(st.Folders) != 1 || len(st.Folders[0].Entries) != api.MaxFilesEntries {
				t.Errorf("folder entries = %d, want %d", len(entryNames(st, "")), api.MaxFilesEntries)
			}
			if st.Omitted != extra+1 {
				t.Errorf("omitted = %d, want %d unique live or deleted entries", st.Omitted, extra+1)
			}
			if got := markOf(st, "a.txt"); got != "D" {
				t.Errorf("deleted entry mark = %q, want D", got)
			}
		})
	}
}
