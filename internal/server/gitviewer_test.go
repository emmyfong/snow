package server

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/emmyfong/snow/internal/gittest"
	"github.com/emmyfong/snow/pkg/api"
)

func TestGitOpensViewerPreview(t *testing.T) {
	repo := t.TempDir()
	gittest.Repo(t, repo)
	dir := filepath.Join(repo, "pkg")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, "a.txt", "inside pkg\n")
	s := newTestServer(t)
	c := connect(t, s, 120, 30)
	git := openGitPane(t, c, dir)
	waitGit(t, c, git, func(st *api.GitState) bool { return !st.Loading && len(st.Worktrees) > 0 })
	c.Send(&api.SidePaneAction{Pane: git, Action: api.GitActOpenViewer, Args: map[string]string{api.ArgGitPath: "pkg/a.txt"}})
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
	var view api.ViewerState
	c.WaitSide(id, func(s *api.SidePaneState) bool {
		return api.DecodeSideState(s, &view) == nil && !view.Loading && view.Path == "a.txt"
	})
	if len(view.Tabs) != 1 || !view.Tabs[0].Preview || len(view.Lines) != 1 || view.Lines[0].Text != "inside pkg" {
		t.Fatalf("git viewer opened %+v", view)
	}
}
