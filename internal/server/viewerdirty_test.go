package server

import (
	"fmt"
	"github.com/emmyfong/snow/pkg/api"
	"testing"
)

func TestTabCapSkipsDirty(t *testing.T) {
	v := &viewerPane{jobs: make(chan viewerJob, 1), active: 2}
	for i := range api.MaxViewerTabs {
		v.tabs = append(v.tabs, api.ViewerTab{Path: fmt.Sprint(i)})
	}
	first, second := new(client), new(client)
	mark := map[string]string{api.ArgViewerTab: "0", api.ArgPath: "0", "dirty": "true"}
	for _, c := range []*client{first, second} {
		if err := v.markDirty(c, mark); err != nil {
			t.Fatal(err)
		}
	}
	mark["dirty"] = "false"
	if err := v.markDirty(first, mark); err != nil {
		t.Fatal(err)
	}
	if !v.tabs[0].Dirty {
		t.Fatal("one client cleared another client's mark")
	}
	if err := v.open("new", 0, false); err != nil {
		t.Fatal(err)
	}
	if v.tabs[0].Path != "0" || v.tabs[1].Path != "2" {
		t.Fatalf("evicted wrong tab: %+v", v.tabs[:2])
	}
}

func TestOtherClientCannotCloseDirtyViewer(t *testing.T) {
	dir := t.TempDir()
	s := newTestServer(t)
	a := connect(t, s, 100, 30)
	a.Send(&api.Attach{Session: "work", Create: true, Dir: dir})
	first := shownPanes(nextLayout(t, a, func(*api.Layout) bool { return true }))[0].ID
	a.Send(&api.Command{Op: api.OpOpenFile, Target: first, Args: map[string]string{api.ArgPath: "x"}})
	l := nextLayout(t, a, func(l *api.Layout) bool { return len(shownPanes(l)) == 2 })
	id := 0
	for _, p := range shownPanes(l) {
		if p.Kind == api.PaneViewer {
			id = p.ID
		}
	}
	b := connect(t, s, 100, 30)
	b.Attach("work")
	args := map[string]string{api.ArgPath: "x", api.ArgViewerTab: "0", "dirty": "true"}
	a.Send(&api.SidePaneAction{Pane: id, Action: api.ViewerActMarkDirty, Args: args})
	b.WaitSide(id, func(msg *api.SidePaneState) bool {
		var st api.ViewerState
		return api.DecodeSideState(msg, &st) == nil && len(st.Tabs) == 1 && st.Tabs[0].Dirty
	})
	for _, msg := range []api.Message{&api.SidePaneAction{Pane: id, Action: api.ViewerActCloseTab, Args: args}, &api.Command{Op: api.OpClose, Target: id}, &api.Command{Op: api.OpCloseWindow, Target: l.Active}, &api.KillSession{Session: "work"}, &api.Shutdown{}} {
		b.Send(msg)
		if got := nextError(t, b); got.Code != api.CodeCommandFailed {
			t.Fatalf("%T returned %+v", msg, got)
		}
	}
}
