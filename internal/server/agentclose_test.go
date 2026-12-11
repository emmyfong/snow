package server

import (
	"strings"
	"testing"

	"github.com/emmyfong/snow/internal/worktree"
)

func TestKeptWorktreeNamesReasonFirst(t *testing.T) {
	path := strings.Repeat("/very-long-folder", 12) + "/agent"
	for reason, err := range map[string]error{"Uncommitted changes": worktree.ErrDirty, "Unreachable commits": worktree.ErrUnreachableCommits} {
		got := keptWorktree(path, err)
		if !strings.HasPrefix(got, reason) || !strings.HasSuffix(got, path) {
			t.Errorf("notice %q, want %q first and the path last", got, reason)
		}
	}
}
