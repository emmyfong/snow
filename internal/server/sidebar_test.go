package server

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/emmyfong/snow/internal/apitest"
	"github.com/emmyfong/snow/internal/gittest"
	"github.com/emmyfong/snow/pkg/api"
)

func openSidebar(t *testing.T, dir string) (*apitest.Client, int) {
	t.Helper()
	s := newTestServer(t)
	c := connect(t, s, 120, 40)
	c.Send(&api.Attach{Session: "work", Create: true, Dir: dir})
	first := focusedID(nextLayout(t, c, func(*api.Layout) bool { return true }))
	c.Send(&api.Command{Op: api.OpOpen, Target: first, Args: map[string]string{api.ArgKind: api.PaneSidebar}})
	l := nextLayout(t, c, func(l *api.Layout) bool { return len(shownPanes(l)) == 2 })
	id := focusedID(l)
	waitSidebar(t, c, id, func(s *api.SidebarState) bool { return s.Files != nil && !s.Files.Loading })
	return c, id
}

func waitSidebar(t *testing.T, c *apitest.Client, id int, accept func(*api.SidebarState) bool) api.SidebarState {
	t.Helper()
	var state api.SidebarState
	c.WaitSide(id, func(msg *api.SidePaneState) bool {
		state = api.SidebarState{}
		return api.DecodeSideState(msg, &state) == nil && accept(&state)
	})
	return state
}

func selectSidebarView(c *apitest.Client, pane int, view string) {
	c.Send(&api.SidePaneAction{Pane: pane, Action: api.SidebarActView, Args: map[string]string{api.ArgSidebarView: view}})
}

func TestSidebarSwitchView(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "readme.txt"), []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, id := openSidebar(t, dir)
	c.Send(&api.SidePaneAction{Pane: id, Action: api.FilesActSelect, Args: map[string]string{api.ArgPath: "readme.txt"}})
	ready := func(s *api.SidebarState) bool { return s.Files != nil && s.Files.Selected == "readme.txt" }
	waitSidebar(t, c, id, ready)
	selectSidebarView(c, id, api.PaneGit)
	waitSidebar(t, c, id, func(s *api.SidebarState) bool { return s.Git != nil && s.Files == nil })
	selectSidebarView(c, id, api.PaneFiles)
	waitSidebar(t, c, id, ready)
}

func TestSidebarPassesActions(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "src"), 0o700); err != nil {
		t.Fatal(err)
	}
	c, id := openSidebar(t, dir)
	c.Send(&api.SidePaneAction{Pane: id, Action: api.FilesActExpand, Args: map[string]string{api.ArgPath: "src"}})
	waitSidebar(t, c, id, func(s *api.SidebarState) bool {
		return s.Files != nil && hasFolder(*s.Files, "src")
	})
}

func TestOpenFileSelectsInSidebar(t *testing.T) {
	dir := t.TempDir()
	gittest.Repo(t, dir)
	if err := os.WriteFile(filepath.Join(dir, "readme.txt"), []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, id := openSidebar(t, dir)
	selectSidebarView(c, id, api.PaneGit)
	waitSidebar(t, c, id, func(s *api.SidebarState) bool {
		return s.Git != nil && !s.Git.Loading && len(s.Git.Worktrees) > 0
	})
	c.Send(&api.SidePaneAction{Pane: id, Action: api.GitActOpenViewer, Args: map[string]string{api.ArgGitPath: "readme.txt"}})
	var viewer int
	nextLayout(t, c, func(l *api.Layout) bool {
		for _, p := range shownPanes(l) {
			if p.Kind == api.PaneViewer {
				viewer = p.ID
				return true
			}
		}
		return false
	})
	c.WaitSide(viewer, func(s *api.SidePaneState) bool {
		var st api.ViewerState
		return api.DecodeSideState(s, &st) == nil && st.Path == "readme.txt"
	})
	st := waitSidebar(t, c, id, func(s *api.SidebarState) bool { return s.Git != nil })
	if st.View != api.PaneGit {
		t.Fatalf("opening the file switched the sidebar to %s", st.View)
	}
	selectSidebarView(c, id, api.PaneFiles)
	waitSidebar(t, c, id, func(s *api.SidebarState) bool {
		return s.Files != nil && s.Files.Selected == "readme.txt"
	})
}
