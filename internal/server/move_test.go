package server

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/emmyfong/snow/internal/apitest"
	"github.com/emmyfong/snow/internal/layout"
	"github.com/emmyfong/snow/pkg/api"
)

func attachForMove(t *testing.T, s *Server, cols, rows int) (*apitest.Client, int) {
	t.Helper()
	c := connect(t, s, cols, rows)
	c.Send(&api.Attach{Session: "work", Create: true})
	l := nextLayout(t, c, func(l *api.Layout) bool { return len(shownPanes(l)) == 1 })
	return c, shownPanes(l)[0].ID
}

func splitForMove(t *testing.T, c *apitest.Client, id int, dir string, count int) []api.PaneInfo {
	t.Helper()
	c.Send(split(id, dir))
	return shownPanes(nextLayout(t, c, func(l *api.Layout) bool { return len(shownPanes(l)) == count }))
}

func moveBeside(pane, partner int, dir string) *api.Command {
	return &api.Command{Op: api.OpMove, Target: pane, Args: map[string]string{api.ArgWith: strconv.Itoa(partner), api.ArgDir: dir}}
}

func TestMoveBesideAPane(t *testing.T) {
	s := newTestServer(t)
	c, first := attachForMove(t, s, 81, 25)
	second := splitForMove(t, c, first, api.DirRight, 2)[1].ID
	third := splitForMove(t, c, second, api.DirDown, 3)[2].ID
	var original *pane
	if !s.call(func(st *state) { _, original = st.sessions["work"].findPane(first) }) || original == nil {
		t.Fatal("first pane is missing")
	}

	c.Send(moveBeside(first, third, api.DirDown))
	after := shownPanes(nextLayout(t, c, func(l *api.Layout) bool { return shownPanes(l)[0].ID == second }))
	if after[1].ID != third || after[2].ID != first || !after[1].Focused ||
		after[2].Rect.X != after[1].Rect.X || after[2].Rect.Y != after[1].Rect.Y+after[1].Rect.H+1 {
		t.Fatalf("panes after moving beside pane %d: %+v", third, after)
	}
	var retained *pane
	if !s.call(func(st *state) { _, retained = st.sessions["work"].findPane(first) }) ||
		retained != original || original.closed.Load() {
		t.Fatal("the move did not retain the running pane")
	}
}

func TestMoveToWindowEdge(t *testing.T) {
	s := newTestServer(t)
	c, first := attachForMove(t, s, 81, 25)
	second := splitForMove(t, c, first, api.DirRight, 2)[1].ID
	third := splitForMove(t, c, second, api.DirDown, 3)[2].ID
	c.Send(&api.Command{Op: api.OpMove, Target: third, Args: map[string]string{api.ArgDir: api.DirUp}})
	after := shownPanes(nextLayout(t, c, func(l *api.Layout) bool { return shownPanes(l)[0].ID == third }))
	if after[0].Rect != (api.Rect{Y: 1, W: 81, H: 11}) || after[1].Rect.Y != 13 || after[2].Rect.Y != 13 {
		t.Fatalf("edge move did not split the full window: %+v", after)
	}
}

func TestMoveRefusedTooSmall(t *testing.T) {
	s := newTestServer(t)
	c, first := attachForMove(t, s, 20, 24)
	before := splitForMove(t, c, first, api.DirDown, 2)
	c.Send(moveBeside(first, before[1].ID, api.DirLeft))
	if e := waitMoveRefusal(t, c); !strings.Contains(e.Message, layout.ErrTooSmall.Error()) {
		t.Fatalf("unexpected refusal: %+v", e)
	}
	c.Send(&api.Command{Op: api.OpFocus, Target: before[1].ID})
	after := shownPanes(nextLayout(t, c, func(*api.Layout) bool { return true }))
	if !slices.Equal(before, after) {
		t.Fatalf("panes changed on refusal: before %+v, after %+v", before, after)
	}
}

func TestMoveRefusedWhileSignInRuns(t *testing.T) {
	s := newTestServer(t)
	c, first := attachForMove(t, s, 80, 24)
	second := splitForMove(t, c, first, api.DirRight, 2)[1].ID
	if !s.call(func(st *state) { st.sessions["work"].shown().ephemeral = true }) {
		t.Fatal("server stopped")
	}
	c.Send(moveBeside(first, second, api.DirDown))
	if e := waitMoveRefusal(t, c); e.Message != "open a new window while sign-in is running" {
		t.Fatalf("unexpected refusal: %+v", e)
	}
}

func waitMoveRefusal(t *testing.T, c *apitest.Client) *api.Error {
	t.Helper()
	deadline := time.Now().Add(apitest.Wait)
	for time.Now().Before(deadline) {
		if msg, err := c.Next(time.Until(deadline)); err != nil {
			t.Fatal(err)
		} else if e, ok := msg.(*api.Error); ok {
			if e.Code != api.CodeCommandFailed {
				t.Fatalf("unexpected refusal: %+v", e)
			}
			return e
		}
	}
	t.Fatal("no move refusal")
	return nil
}

func TestSwapWithNamedPane(t *testing.T) {
	s := newTestServer(t)
	c, first := attachForMove(t, s, 81, 25)
	second := splitForMove(t, c, first, api.DirRight, 2)[1].ID
	before := splitForMove(t, c, second, api.DirDown, 3)
	third := before[2].ID
	c.Send(&api.Command{Op: api.OpSwap, Target: first, Args: map[string]string{api.ArgWith: strconv.Itoa(third)}})
	after := shownPanes(nextLayout(t, c, func(l *api.Layout) bool { return shownPanes(l)[0].ID == third }))
	if after[0].Rect != before[0].Rect || after[2].Rect != before[2].Rect || after[2].ID != first || !after[0].Focused {
		t.Fatalf("named swap did not exchange the requested panes and retain focus: %+v", after)
	}
}

func TestMoveIsSaved(t *testing.T) {
	s, projects := projectServer(t)
	c := connect(t, s, 100, 30)
	_, chat := openIn(t, c, "work", t.TempDir())
	folder := chatFolderOf(t, s, chat)
	ps := splitForMove(t, c, chat, api.DirLeft, 2)
	if got := savedTemplate(t, projects, folder).Kinds(); !slices.Equal(got, []string{api.PaneTerminal, api.PaneChat}) {
		t.Fatalf("initial saved kinds: %v", got)
	}
	c.Send(moveBeside(ps[0].ID, chat, api.DirRight))
	nextLayout(t, c, func(l *api.Layout) bool { return shownPanes(l)[0].ID == chat })
	eventually(t, "the move is saved", func() bool {
		raw, err := projects.LoadLayout(projectKey(folder))
		var tmpl layout.Template
		return err == nil && json.Unmarshal(raw, &tmpl) == nil &&
			slices.Equal(tmpl.Kinds(), []string{api.PaneChat, api.PaneTerminal})
	})
}
