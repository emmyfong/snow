package server

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/emmyfong/snow/internal/gittest"
	"github.com/emmyfong/snow/pkg/api"
)

func TestGitOpensViewerPreview(t *testing.T) {
	testGitOpensViewerPreview(t, t.TempDir())
}

func testGitOpensViewerPreview(t *testing.T, repo string) {
	t.Helper()
	gittest.Repo(t, repo)
	dir := filepath.Join(repo, "pkg")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, "a.txt", "inside pkg\n")
	writeFile(t, repo, "root.txt", "at the root\n")
	s := newTestServer(t)
	c := connect(t, s, 120, 30)
	git := openGitPane(t, c, dir)
	waitGit(t, c, git, func(st *api.GitState) bool { return !st.Loading && len(st.Worktrees) > 0 })
	preview := func(path string) {
		c.Send(&api.SidePaneAction{Pane: git, Action: api.GitActOpenViewer, Args: map[string]string{api.ArgGitPath: path}})
	}
	preview("root.txt")
	var id int
	nextLayout(t, c, func(l *api.Layout) bool {
		for _, p := range shownPanes(l) {
			if p.Kind == api.PaneViewer {
				id = p.ID
				return true
			}
		}
		return false
	})
	view := waitViewerPath(t, c, id, "root.txt")
	if len(view.Tabs) != 1 || !view.Tabs[0].Preview {
		t.Fatalf("git viewer opened %+v", view)
	}
	preview("pkg/a.txt")
	view = waitViewerPath(t, c, id, "pkg/a.txt")
	if len(view.Tabs) != 1 || !view.Tabs[0].Preview || len(view.Lines) != 1 || view.Lines[0].Text != "inside pkg" {
		t.Fatalf("git viewer opened %+v", view)
	}
	preview("root.txt")
	view = waitViewerPath(t, c, id, "root.txt")
	if len(view.Tabs) != 1 || !view.Tabs[0].Preview || len(view.Lines) != 1 || view.Lines[0].Text != "at the root" {
		t.Fatalf("git viewer returned %+v", view)
	}
	c.Send(&api.Command{Op: api.OpOpenFile, Target: git, Args: map[string]string{api.ArgPath: "a.txt", api.ArgPreview: "1"}})
	view = waitViewerPath(t, c, id, "pkg/a.txt")
	want, err := os.Stat(repo)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.Stat(view.Folder)
	if err != nil || !os.SameFile(want, got) || len(view.Tabs) != 1 {
		t.Fatalf("nested file open changed the viewer root: %+v", view)
	}
}
