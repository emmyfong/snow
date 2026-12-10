package server

import (
	"strings"
	"testing"

	"github.com/emmyfong/snow/internal/worktree"
)

func TestKeptWorktreeNamesReasonFirst(t *testing.T) {
	const path = "/tmp/a-long-worktree-path"
	got := keptWorktree(path, worktree.ErrDirty)
	if !strings.HasPrefix(got, "Kept the worktree because it has uncommitted changes:") || !strings.HasSuffix(got, path) {
		t.Fatalf("keptWorktree() = %q, want reason before path", got)
	}
}
