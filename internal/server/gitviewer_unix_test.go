//go:build !windows

package server

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/emmyfong/snow/pkg/api"
)

func TestGitOpensViewerPreviewThroughAlias(t *testing.T) {
	folder, alias := t.TempDir(), filepath.Join(t.TempDir(), "checkout-alias")
	if err := os.Symlink(folder, alias); err != nil {
		t.Fatal(err)
	}
	testGitOpensViewerPreview(t, alias)
}

func TestGitViewerRootMatchesCheckoutAlias(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "pkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(t.TempDir(), "checkout-alias")
	if err := os.Symlink(root, alias); err != nil {
		t.Fatal(err)
	}
	got := gitViewerRoot(filepath.Join(alias, "pkg"), "", []api.GitWorktree{{Path: root}})
	if got != alias {
		t.Fatalf("checkout root = %q, want %q", got, alias)
	}
}
