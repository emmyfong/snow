package server

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/emmyfong/snow/internal/apitest"
	"github.com/emmyfong/snow/internal/layout"
	"github.com/emmyfong/snow/internal/store"
	"github.com/emmyfong/snow/pkg/api"
)

func TestRestoreViewerTabs(t *testing.T) {
	dir, folder := t.TempDir(), t.TempDir()
	writeFile(t, folder, "shown.txt", "shown text\n")
	tabs := []store.ViewerTab{{Path: "hidden.txt", Preview: true}, {Path: "shown.txt"}}
	c, pane := restoreViewer(t, dir, folder, tabs, 1)
	st := waitViewerPath(t, c, pane, "shown.txt")
	want := []api.ViewerTab{{Path: "hidden.txt", Preview: true}, {Path: "shown.txt"}}
	if !reflect.DeepEqual(st.Tabs, want) || st.Active != 1 || st.Error != "" ||
		len(st.Lines) != 1 || st.Lines[0].Text != "shown text" {
		t.Fatalf("restored viewer %+v", st)
	}
	c.Send(&api.SidePaneAction{Pane: pane, Action: api.ViewerActSelectTab, Args: map[string]string{api.ArgViewerTab: "0"}})
	st = waitViewerPath(t, c, pane, "hidden.txt")
	if st.Error == "" {
		t.Fatal("the hidden file should show its read error when selected")
	}
	disk, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	saved(t, disk, "view", func(snap store.Snapshot) bool {
		view := snap.Windows[0].Panes[0].Viewer
		return view != nil && view.Active == 0 && reflect.DeepEqual(view.Tabs, tabs)
	})
}

func TestRestoreViewerDropsBadPath(t *testing.T) {
	dir, folder := t.TempDir(), t.TempDir()
	writeFile(t, folder, "shown.txt", "shown text\n")
	c, pane := restoreViewer(t, dir, folder, []store.ViewerTab{{Path: "../outside"}, {Path: "shown.txt"}}, 0)
	st := waitViewerPath(t, c, pane, "shown.txt")
	if len(st.Tabs) != 1 || st.Tabs[0].Path != "shown.txt" || st.Active != 0 {
		t.Fatalf("restored viewer %+v", st)
	}
}

func TestRestoreViewerMissingFile(t *testing.T) {
	c, pane := restoreViewer(t, t.TempDir(), t.TempDir(), []store.ViewerTab{{Path: "missing.txt", Preview: true}}, 0)
	st := waitViewerPath(t, c, pane, "missing.txt")
	if len(st.Tabs) != 1 || !st.Tabs[0].Preview || !strings.HasPrefix(st.Error, "missing.txt: ") {
		t.Fatalf("restored viewer %+v", st)
	}
}

func restoreViewer(t *testing.T, dir, folder string, tabs []store.ViewerTab, active int) (*apitest.Client, int) {
	t.Helper()
	raw, err := json.Marshal(layout.New(7))
	if err != nil {
		t.Fatal(err)
	}
	writeSnapshot(t, dir, store.Snapshot{Name: "view", Windows: []store.Window{{
		Index: 0, Layout: raw, Focused: 7,
		Panes: []store.Pane{{ID: 7, Kind: api.PaneViewer, Folder: folder, Viewer: &store.ViewerTabs{Tabs: tabs, Active: active}}},
	}}})
	s, _ := restoreServer(t, dir)
	c := connect(t, s, 100, 30)
	c.Send(&api.Attach{Session: "view"})
	l := nextLayout(t, c, func(l *api.Layout) bool { return len(shownPanes(l)) == 1 })
	pane := shownPanes(l)[0]
	if pane.Kind != api.PaneViewer {
		t.Fatalf("restored pane %+v, want viewer", pane)
	}
	return c, pane.ID
}
