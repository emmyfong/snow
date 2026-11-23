package session

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/emmyfong/snow/internal/client/mouse"
	"github.com/emmyfong/snow/internal/client/ui"
	"github.com/emmyfong/snow/pkg/api"
)

func click(x, y int) tea.MouseClickMsg {
	return tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}
}

func motion(x, y int) tea.MouseMotionMsg {
	return tea.MouseMotionMsg{X: x, Y: y, Button: tea.MouseLeft}
}

func release(x, y int) tea.MouseReleaseMsg {
	return tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft}
}

// threePaneScreen is h(1, v(2, 3)) at 80x24, with pane 2 focused: pane 1 at
// columns 0-39, a border at column 40, pane 2 above pane 3 on the right, and
// a border at row 11 on the right.
func threePaneScreen(t *testing.T) (*Model, *recorder) {
	t.Helper()
	r := &recorder{}
	m := New(r.send)
	m.now = fixedClock
	m.SetSize(80, 24)
	panes := threePanes(80, 24)
	m.Update(&api.Layout{Session: "api", Active: 1, Windows: []api.WindowInfo{
		{Index: 1, Name: "dev", Panes: panes},
		{Index: 2, Name: "logs"},
	}})
	return m, r
}

func lastMouse(t *testing.T, r *recorder) *api.Mouse {
	t.Helper()
	if len(r.sent) == 0 {
		t.Fatal("nothing sent")
	}
	ev, ok := r.sent[len(r.sent)-1].(*api.Mouse)
	if !ok {
		t.Fatalf("sent %T, want *api.Mouse", r.sent[len(r.sent)-1])
	}
	return ev
}

func TestClickPaneFocusesIt(t *testing.T) {
	m, r := threePaneScreen(t)
	m.Update(click(5, 5))
	c := lastCommand(t, r)
	if c.Op != api.OpFocus || c.Target != 1 {
		t.Fatalf("sent %+v, want focus pane 1", c)
	}
	if len(r.sent) != 1 {
		t.Fatalf("sent %d messages, want 1: a plain pane gets no mouse event", len(r.sent))
	}
}

func TestClickFocusedPaneSendsNothing(t *testing.T) {
	m, r := threePaneScreen(t)
	m.Update(click(50, 3)) // pane 2 has the focus
	m.Update(release(50, 3))
	if len(r.sent) != 0 {
		t.Fatalf("sent %v, want nothing", r.sent)
	}
}

func TestClickTabSelectsWindow(t *testing.T) {
	testClickTabSelectsWindow(t)
}

func TestWindowBarClickSelectsWindow(t *testing.T) {
	testClickTabSelectsWindow(t)
}

func testClickTabSelectsWindow(t *testing.T) {
	m, r := threePaneScreen(t)
	_, spans := ui.WindowBarRow(m.theme, m.windowBarOptions())
	for _, want := range []int{2, 1, 2} {
		found := false
		for _, span := range spans {
			if span.Kind != ui.TopBarTab || span.Index != want {
				continue
			}
			x := span.X + span.W/2
			m.Update(click(x, 0))
			if c := lastCommand(t, r); c.Op != api.OpSelectWindow || c.Target != want {
				t.Fatalf("click at column %d sent %+v, want select-window %d", x, c, want)
			}
			found = true
			break
		}
		if !found {
			t.Fatalf("window bar has no tab span for window %d", want)
		}
	}
	r.sent = nil
	m.Update(click(70, 0))  // the bar, not a tab
	m.Update(click(30, 23)) // the status line
	if len(r.sent) != 0 {
		t.Fatalf("sent %v for clicks outside the tabs", r.sent)
	}
}

func TestHitTabCloseGlyph(t *testing.T) {
	m, _ := threePaneScreen(t)
	_, spans := ui.WindowBarRow(m.theme, m.windowBarOptions())
	var tab, closeSpan *ui.TopBarSpan
	for i := range spans {
		span := &spans[i]
		if span.Index != 1 {
			continue
		}
		switch span.Kind {
		case ui.TopBarTab:
			tab = span
		case ui.TopBarTabClose:
			closeSpan = span
		}
	}
	if tab == nil || closeSpan == nil {
		t.Fatalf("shown tab spans: tab=%+v close=%+v", tab, closeSpan)
	}
	if got := m.hit(closeSpan.X+1, 0); got.Kind != mouse.TabClose || got.Window != 1 {
		t.Fatalf("close glyph hit %+v, want tab close for window 1", got)
	}
	if got := m.hit(tab.X+1, 0); got.Kind != mouse.Tab || got.Window != 1 {
		t.Fatalf("tab name hit %+v, want tab for window 1", got)
	}
}

func TestClickTabCloseAsksToClose(t *testing.T) {
	m, r := threePaneScreen(t)
	_, spans := ui.WindowBarRow(m.theme, m.windowBarOptions())
	for _, span := range spans {
		if span.Kind != ui.TopBarTabClose || span.Index != 1 {
			continue
		}
		m.Update(click(span.X+1, 0))
		if m.confirm == nil || len(r.sent) != 0 {
			t.Fatalf("confirm open=%v sent=%v; want question before close", m.confirm != nil, r.sent)
		}
		m.Update(press('y', 0, "y"))
		if c := lastCommand(t, r); c.Op != api.OpCloseWindow || c.Target != 1 {
			t.Fatalf("confirmed click sent %+v, want close-window 1", c)
		}
		return
	}
	t.Fatal("shown tab has no close span")
}

// TestMiddleClickTabCloseAsksToClose: a middle click on the shown tab's close mark
// opens the same question as a middle click on the rest of the tab.
func TestMiddleClickTabCloseAsksToClose(t *testing.T) {
	m, r := threePaneScreen(t)
	_, spans := ui.WindowBarRow(m.theme, m.windowBarOptions())
	for _, span := range spans {
		if span.Kind != ui.TopBarTabClose || span.Index != 1 {
			continue
		}
		m.Update(tea.MouseClickMsg{X: span.X + 1, Y: 0, Button: tea.MouseMiddle})
		if m.confirm == nil || len(r.sent) != 0 {
			t.Fatalf("confirm open=%v sent=%v; want question before close", m.confirm != nil, r.sent)
		}
		return
	}
	t.Fatal("shown tab has no close span")
}

// TestClickSessionNameOpensTheList: a left click on the session menu opens the same
// list as Ctrl+b s.
func TestClickSessionNameOpensTheList(t *testing.T) {
	m, _ := switchScreen(t, 80, 24)
	m.Update(click(2, 0))
	if m.switcher == nil {
		t.Fatal("the click did not open the session list")
	}
	byMouse := plain(m)
	key, _ := switchScreen(t, 80, 24)
	openSessions(key)
	if key.switcher == nil {
		t.Fatal("Ctrl+b s did not open the session list")
	}
	if byMouse != plain(key) {
		t.Fatalf("the click and the key drew different lists:\n%s\n---\n%s", byMouse, plain(key))
	}
}

// TestClickSessionNameIgnoredWhileAPopupIsOpen: a popup or a prompt keeps
// the click, so the list never opens behind it.
func TestClickSessionNameIgnoredWhileAPopupIsOpen(t *testing.T) {
	for name, open := range map[string]func(*Model){
		"picker": func(m *Model) { m.Update(ctrlB); m.Update(press('%', 0, "%")) },
		"prompt": func(m *Model) { m.Update(ctrlB); m.Update(press(':', 0, ":")) },
	} {
		m, _ := switchScreen(t, 80, 24)
		open(m)
		m.Update(click(2, 0))
		if m.switcher != nil {
			t.Errorf("%s: the click opened the session list", name)
		}
	}
}

func TestClickWindowBarNewWindowOpensTheDialog(t *testing.T) {
	m, _ := threePaneScreen(t)
	_, spans := ui.WindowBarRow(m.theme, m.windowBarOptions())
	for _, span := range spans {
		if span.Kind == ui.TopBarNewWindow {
			m.Update(click(span.X, 0))
			if m.over == nil || m.picker != nil {
				t.Fatalf("new-window click opened dialog=%v picker=%v", m.over != nil, m.picker != nil)
			}
			return
		}
	}
	t.Fatal("window bar has no new-window button")
}

func TestClickNeedsYouBadgeOpensInbox(t *testing.T) {
	m, _ := threePaneScreen(t)
	m.agents = []api.AgentInfo{{Session: "api", Pane: 1, State: api.AgentNeedsYou}}
	_, spans := ui.WindowBarRow(m.theme, m.windowBarOptions())
	for _, span := range spans {
		if span.Kind == ui.TopBarNeedsYou {
			m.Update(click(span.X, 0))
			if m.over == nil {
				t.Fatal("needs-you click did not open the inbox")
			}
			return
		}
	}
	t.Fatal("window bar has no needs-you badge")
}

func TestOnlyTheLeftButtonSelectsAndFocuses(t *testing.T) {
	m, r := threePaneScreen(t)
	m.Update(tea.MouseClickMsg{X: 5, Y: 5, Button: tea.MouseMiddle})
	m.Update(tea.MouseClickMsg{X: 15, Y: 23, Button: tea.MouseMiddle})
	m.Update(tea.MouseClickMsg{X: 40, Y: 5, Button: tea.MouseRight})
	m.Update(motion(30, 5))
	if len(r.sent) != 0 {
		t.Fatalf("sent %v for non-left clicks", r.sent)
	}
}

// clickGlyph clicks the first cell of glyph in the drawn screen, so a test
// clicks what the user sees.
func clickGlyph(t *testing.T, m *Model, glyph string) {
	t.Helper()
	for y, row := range strings.Split(ansi.Strip(content(m)), "\n") {
		if y == 0 {
			continue
		}
		if x := strings.Index(row, glyph); x >= 0 {
			m.Update(click(ansi.StringWidth(row[:x]), y))
			return
		}
	}
	t.Fatalf("no %q on screen:\n%s", glyph, content(m))
}

// TestClickCloseMarkAsksToClose: the × on the focused pane's border asks
// before it closes, like the menu item, and does not start a resize drag.
func TestClickCloseMarkAsksToClose(t *testing.T) {
	m, r := threePaneScreen(t)
	clickGlyph(t, m, m.theme.Glyphs.Close) // pane 2's top-right corner, on the divider
	if m.confirm == nil || m.drag != nil || len(r.sent) != 0 {
		t.Fatalf("confirm %v, drag %v, sent %v; want a question and no drag", m.confirm != nil, m.drag != nil, r.sent)
	}
	if got := content(m); !strings.Contains(got, "Close this pane") {
		t.Fatalf("no close question:\n%s", got)
	}
	m.Update(press('y', 0, "y"))
	if c := lastCommand(t, r); c.Op != api.OpClose || c.Target != 2 {
		t.Fatalf("sent %+v, want close pane 2", c)
	}
}

// TestClickCloseMarkOnTopPaneAsksToClose uses the reserved top header.
func TestClickCloseMarkOnTopPaneAsksToClose(t *testing.T) {
	r := &recorder{}
	m := New(r.send)
	m.now = fixedClock
	m.SetSize(80, 24)
	panes := []api.PaneInfo{
		{ID: 1, Rect: api.Rect{Y: 1, W: 80, H: 10}, Profile: "pwsh", Focused: true},
		{ID: 2, Rect: api.Rect{Y: 12, W: 80, H: 10}, Profile: "cmd"},
	}
	m.Update(&api.Layout{Session: "api", Active: 1, Windows: []api.WindowInfo{{Index: 1, Name: "dev", Panes: panes}}})
	fill(m, panes)
	clickGlyph(t, m, m.theme.Glyphs.Close)
	if m.confirm == nil || m.drag != nil || len(r.sent) != 0 {
		t.Fatalf("confirm %v, drag %v, sent %v; want a question and no drag", m.confirm != nil, m.drag != nil, r.sent)
	}
	m.Update(press('y', 0, "y"))
	if c := lastCommand(t, r); c.Op != api.OpClose || c.Target != 1 {
		t.Fatalf("sent %+v, want close pane 1", c)
	}
}

// TestClickBelowCloseMarkStillResizes: the mark takes one cell, not the whole
// border.
func TestClickBelowCloseMarkStillResizes(t *testing.T) {
	m, _ := threePaneScreen(t)
	m.Update(click(40, 2))
	if m.drag == nil {
		t.Fatal("the border below the mark no longer starts a drag")
	}
}

func TestBorderDragSendsResizes(t *testing.T) {
	m, r := threePaneScreen(t)
	m.Update(click(40, 6))
	m.Update(motion(43, 6))
	c := lastCommand(t, r)
	if c.Op != api.OpResize || c.Target != 1 || c.Args[api.ArgDir] != api.DirRight || c.Args[api.ArgCells] != "3" {
		t.Fatalf("sent %+v, want resize pane 1 right by 3", c)
	}
	m.Update(release(43, 5))
	n := len(r.sent)
	m.Update(motion(50, 5)) // after the release, motion is not a drag
	if len(r.sent) != n {
		t.Fatalf("motion after release sent %v", r.sent[n:])
	}
}

func TestBorderDragFollowsTheNewLayout(t *testing.T) {
	m, r := threePaneScreen(t)
	m.Update(click(40, 6))
	m.Update(motion(45, 6))
	// The server moved the border only to column 43.
	moved := threePanes(80, 24)
	moved[0].Rect.W = 43
	moved[1].Rect.X, moved[1].Rect.W = 44, 36
	moved[2].Rect.X, moved[2].Rect.W = 44, 36
	m.Update(&api.Layout{Session: "api", Active: 1, Windows: []api.WindowInfo{{Index: 1, Name: "dev", Panes: moved}}})
	m.Update(motion(46, 6))
	c := lastCommand(t, r)
	if c.Target != 1 || c.Args[api.ArgCells] != "3" {
		t.Fatalf("sent %+v, want 3 more cells: the pointer is 3 right of the border", c)
	}
}

func TestHorizontalBorderDrag(t *testing.T) {
	m, r := threePaneScreen(t)
	m.Update(click(60, 12))
	m.Update(motion(60, 9))
	c := lastCommand(t, r)
	if c.Op != api.OpResize || c.Target != 3 || c.Args[api.ArgDir] != api.DirUp || c.Args[api.ArgCells] != "3" {
		t.Fatalf("sent %+v, want resize pane 3 up by 3", c)
	}
}

func TestHorizontalBorderDragAfterLayout(t *testing.T) {
	for _, tt := range []struct {
		name      string
		borderY   int
		wantCells string
	}{
		{"accepted", 14, ""},
		{"clamped", 13, "1"},
		{"rejected", 11, "3"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m, r := threePaneScreen(t)
			m.Update(click(60, 12))
			m.Update(motion(60, 15))
			moved := threePanes(80, 24)
			moved[1].Rect.H = tt.borderY - moved[1].Rect.Y
			moved[2].Rect.Y = tt.borderY + 1
			moved[2].Rect.H = 22 - moved[2].Rect.Y
			m.Update(&api.Layout{Session: "api", Active: 1, Windows: []api.WindowInfo{{Index: 1, Name: "dev", Panes: moved}}})
			r.sent = nil
			m.Update(motion(60, 15))
			if tt.wantCells == "" {
				if len(r.sent) != 0 {
					t.Fatalf("stationary pointer after accepted layout sent %v", r.sent)
				}
			} else if c := lastCommand(t, r); c.Op != api.OpResize || c.Target != 2 || c.Args[api.ArgDir] != api.DirDown || c.Args[api.ArgCells] != tt.wantCells {
				t.Fatalf("stationary pointer sent %+v, want resize pane 2 down by %s", c, tt.wantCells)
			}
			r.sent = nil
			m.Update(motion(60, 16))
			if c := lastCommand(t, r); c.Op != api.OpResize || c.Target != 2 || c.Args[api.ArgDir] != api.DirDown || c.Args[api.ArgCells] != "1" {
				t.Fatalf("new pointer sent %+v, want resize pane 2 down by 1", c)
			}
		})
	}
}

func mousePane(t *testing.T) (*Model, *recorder) {
	t.Helper()
	m, r := threePaneScreen(t)
	m.Update(&api.PaneUpdate{Pane: 1, Mouse: true}) // pane 1 runs a program that wants the mouse
	return m, r
}

// TestPaneThatWantsTheMouseGetsIt: htop must get the clicks inside its pane.
func TestPaneThatWantsTheMouseGetsIt(t *testing.T) {
	m, r := mousePane(t)
	m.Update(click(5, 7))
	if len(r.sent) != 2 {
		t.Fatalf("sent %v, want a focus command and the click", r.sent)
	}
	if c := r.sent[0].(*api.Command); c.Op != api.OpFocus || c.Target != 1 {
		t.Fatalf("first message %+v, want focus pane 1", c)
	}
	ev := lastMouse(t, r)
	if ev.Pane != 1 || ev.X != 5 || ev.Y != 5 || ev.Button != api.ButtonLeft || ev.Action != api.ActionPress {
		t.Fatalf("mouse event %+v, want a left press at 5,5 of pane 1", ev)
	}
	m.Update(release(7, 7))
	if ev := lastMouse(t, r); ev.Action != api.ActionRelease || ev.X != 7 {
		t.Fatalf("release %+v", ev)
	}
}

func TestMousePaneCellsAreRelativeToThePane(t *testing.T) {
	m, r := threePaneScreen(t)
	m.Update(&api.PaneUpdate{Pane: 3, Mouse: true})
	m.Update(click(45, 21)) // pane 3 starts at column 41, row 12 in pane-area coordinates
	if ev := lastMouse(t, r); ev.Pane != 3 || ev.X != 4 || ev.Y != 8 {
		t.Fatalf("mouse event %+v, want cell 4,8 of pane 3", ev)
	}
}

func TestGrabbedPaneKeepsTheDragOutsideIt(t *testing.T) {
	m, r := mousePane(t)
	m.Update(click(5, 7))
	m.Update(motion(70, 40)) // far outside pane 1
	ev := lastMouse(t, r)
	if ev.Pane != 1 || ev.Action != api.ActionMotion || ev.X != 39 || ev.Y != 20 {
		t.Fatalf("motion %+v, want the pointer held at pane 1's last cell 39,20", ev)
	}
	m.Update(motion(-3, -3))
	if ev := lastMouse(t, r); ev.X != 0 || ev.Y != 0 {
		t.Fatalf("motion %+v, want the pointer held at 0,0", ev)
	}
	m.Update(release(70, 40))
	if ev := lastMouse(t, r); ev.Action != api.ActionRelease || ev.Pane != 1 {
		t.Fatalf("release %+v", ev)
	}
	n := len(r.sent)
	m.Update(motion(5, 5))
	m.Update(release(5, 5))
	if len(r.sent) != n {
		t.Fatalf("events after the release reached the program: %v", r.sent[n:])
	}
}

func TestWheelGoesToPaneThatWantsTheMouse(t *testing.T) {
	m, r := mousePane(t)
	m.Update(tea.MouseWheelMsg{X: 10, Y: 5, Button: tea.MouseWheelDown})
	ev := lastMouse(t, r)
	if ev.Pane != 1 || ev.Button != api.ButtonWheelDown || ev.Action != api.ActionPress || ev.X != 10 || ev.Y != 3 {
		t.Fatalf("wheel %+v, want wheeldown at 10,3 of pane 1 (the pane under the pointer, not the focused one)", ev)
	}
	r.sent = nil
	m.Update(tea.MouseWheelMsg{X: 40, Y: 4, Button: tea.MouseWheelUp}) // a border
	m.Update(tea.MouseWheelMsg{X: 10, Y: 5, Button: tea.MouseWheelLeft})
	m.Update(tea.MouseWheelMsg{X: 50, Y: 4, Button: tea.MouseWheelUp}) // pane 2 did not ask: copy mode opens
	if ev := mouseSent(r); ev != nil {
		t.Fatalf("sent %+v, want no mouse event", ev)
	}
}

func TestMouseOffUpdateStopsForwarding(t *testing.T) {
	m, r := mousePane(t)
	m.Update(&api.PaneUpdate{Pane: 1}) // the program turned the mouse off
	m.Update(tea.MouseWheelMsg{X: 10, Y: 5, Button: tea.MouseWheelDown})
	if ev := mouseSent(r); ev != nil {
		t.Fatalf("sent %+v after the program stopped asking", ev)
	}
}

func TestMouseIgnoredWhileAPopupIsOpen(t *testing.T) {
	m, r := pickerScreen(t, 80, 24)
	m.Update(ctrlB)
	m.Update(press('%', 0, "%"))
	m.Update(click(5, 5))
	m.Update(click(15, 23))
	if len(r.sent) != 0 {
		t.Fatalf("sent %v while the picker was open", r.sent)
	}
}

func TestMouseCancelsAWaitingPrefix(t *testing.T) {
	m, r := threePaneScreen(t)
	m.Update(ctrlB)
	m.Update(click(50, 3))
	m.Update(press('z', 0, "z"))
	if got := r.keys(); len(got) != 1 || got[0] != "z" {
		t.Fatalf("sent %v, want z to reach the pane after the click ended the prefix", r.sent)
	}
}

func TestViewAsksForTheMouse(t *testing.T) {
	m, _ := threePaneScreen(t)
	if got := m.View().MouseMode; got != tea.MouseModeCellMotion {
		t.Fatalf("MouseMode = %v, want cell motion: drags need motion events", got)
	}
}

func TestMouseBeforeFirstLayout(t *testing.T) {
	m := screen(80, 24)
	for _, msg := range []tea.Msg{click(5, 5), motion(6, 5), release(6, 5), tea.MouseWheelMsg{X: 1, Y: 1, Button: tea.MouseWheelUp}, click(5, 23)} {
		m.Update(msg)
	}
	if m.drag != nil || m.grab != nil {
		t.Fatal("mouse events before the first layout started a drag or grabbed a pane")
	}
}

// A release can be lost: the pointer leaves the window, or another program
// takes the mouse. The next press must start clean.
func TestPressClearsADragWhoseReleaseWasLost(t *testing.T) {
	m, r := threePaneScreen(t)
	m.Update(click(40, 6)) // a border drag starts
	m.Update(click(50, 4)) // the release never came; a new press
	m.Update(motion(55, 4))
	for _, s := range r.sent {
		if c, ok := s.(*api.Command); ok && c.Op == api.OpResize {
			t.Fatalf("a stale drag sent %+v", c)
		}
	}
	if m.drag != nil {
		t.Fatal("the drag survived a new press")
	}
}

func TestPressClearsAGrabWhoseReleaseWasLost(t *testing.T) {
	m, r := mousePane(t)
	m.Update(click(5, 7)) // pane 1 grabs the pointer
	m.Update(click(50, 4))
	r.sent = nil
	m.Update(motion(8, 8))
	m.Update(release(8, 8))
	if ev := mouseSent(r); ev != nil {
		t.Fatalf("a stale grab sent %+v", ev)
	}
}

func TestReleaseEndsEveryDragAndGrab(t *testing.T) {
	m, _ := mousePane(t)
	m.Update(click(5, 7))
	m.drag = nil
	m.Update(release(5, 7))
	if m.grab != nil {
		t.Fatal("release left the grab")
	}
	m, _ = threePaneScreen(t)
	m.Update(click(40, 6))
	m.Update(tea.MouseReleaseMsg{X: 40, Y: 6, Button: tea.MouseRight}) // another button's release
	if m.drag != nil {
		t.Fatal("a release left the drag")
	}
}

// mouseSent returns the first mouse event r sent to a program, or nil.
func mouseSent(r *recorder) *api.Mouse {
	for _, s := range r.sent {
		if ev, ok := s.(*api.Mouse); ok {
			return ev
		}
	}
	return nil
}
