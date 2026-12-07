package session

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/emmyfong/snow/internal/client/mouse"
	"github.com/emmyfong/snow/pkg/api"
)

func TestGripPressStartsMove(t *testing.T) {
	m, r := threePaneScreen(t)
	m.Update(click(41, 12)) // grip on the lower pane's divider
	if m.move == nil || m.move.pane != 3 || m.drag != nil || m.dragFrom != nil || len(r.sent) != 0 {
		t.Fatalf("grip press: move=%+v, resize=%v, copy=%v, sent=%v", m.move, m.drag, m.dragFrom, r.sent)
	}
	m.Update(release(41, 12))
	if m.move != nil || m.focused().ID != 2 || len(r.sent) != 0 {
		t.Fatalf("grip click: move=%+v, focus=%d, sent=%v", m.move, m.focused().ID, r.sent)
	}
}

func TestDropSendsOneCommandOnRelease(t *testing.T) {
	for _, tc := range []struct {
		name     string
		x, y     int
		op, side string
		partner  int
	}{
		{"side", 41, 7, api.OpMove, api.DirLeft, 2},
		{"center", 60, 7, api.OpSwap, "", 2},
		{"edge", 3, 7, api.OpMove, api.DirLeft, 0},
		{"outside", 60, 23, "", "", 0},
		{"own pane", 21, 8, "", "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, r := threePaneScreen(t)
			m.Update(click(0, 1))
			m.Update(motion(tc.x, tc.y))
			if len(r.sent) != 0 {
				t.Fatalf("motion sent %v", r.sent)
			}
			m.Update(release(tc.x, tc.y))
			if m.move != nil {
				t.Fatal("release left the drag open")
			}
			if tc.op == "" {
				if len(r.sent) != 0 {
					t.Fatalf("invalid drop sent %v", r.sent)
				}
				return
			}
			cmd := lastCommand(t, r)
			if len(r.sent) != 1 || cmd.Target != 1 || cmd.Op != tc.op || cmd.With() != tc.partner || cmd.Args[api.ArgDir] != tc.side {
				t.Fatalf("sent %v; command %+v", r.sent, cmd)
			}
		})
	}
}

func TestReleaseUsesCurrentZone(t *testing.T) {
	m, r := threePaneScreen(t)
	m.Update(click(0, 1))
	m.Update(motion(60, 7))
	if m.move.zone.Kind != mouse.SwapZone {
		t.Fatalf("motion zone: %+v", m.move.zone)
	}
	m.Update(release(3, 7))
	cmd := lastCommand(t, r)
	if cmd.Op != api.OpMove || cmd.With() != 0 || cmd.Args[api.ArgDir] != api.DirLeft {
		t.Fatalf("release used the motion zone: %+v", cmd)
	}
}

func TestMoveCancelsWithoutSending(t *testing.T) {
	for _, tc := range []struct {
		name   string
		cancel func(*Model)
	}{
		{"escape", func(m *Model) { m.Update(tea.KeyPressMsg{Code: tea.KeyEscape}) }},
		{"right click", func(m *Model) { m.Update(tea.MouseClickMsg{X: 60, Y: 7, Button: tea.MouseRight}) }},
		{"lost release", func(m *Model) { m.Update(click(60, 7)) }},
		{"pane gone", func(m *Model) {
			w := *m.shown()
			w.Panes = w.Panes[1:]
			m.Update(&api.Layout{Session: "api", Active: w.Index, Windows: []api.WindowInfo{w}})
		}},
		{"window changed", func(m *Model) {
			m.Update(&api.Layout{Session: "api", Active: 2, Windows: m.layout.Windows})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, r := threePaneScreen(t)
			m.Update(click(0, 1))
			m.Update(motion(60, 7))
			tc.cancel(m)
			m.Update(release(60, 7))
			if m.move != nil || len(r.sent) != 0 || m.menu != nil {
				t.Fatalf("cancel: move=%+v, sent=%v, menu=%v", m.move, r.sent, m.menu)
			}
		})
	}
}

func TestCopyModeCancelsMoveAndOwnsSubsequentPress(t *testing.T) {
	m, r := threePaneScreen(t)
	m.Update(click(0, 1))
	m.Update(motion(60, 7))
	if !m.enterCopyOn(1) || m.move != nil {
		t.Fatalf("copy: copy=%v, move=%+v", m.copy, m.move)
	}
	m.Update(click(0, 1))
	m.Update(release(60, 7))
	for _, msg := range r.sent {
		if _, ok := msg.(*api.Command); ok {
			t.Fatalf("copy mode sent a command: %v", msg)
		}
	}
	if m.move != nil {
		t.Fatal("copy mode let the grip start another move")
	}
}

func TestHeaderPressIsNotSentToProgram(t *testing.T) {
	m, r := threePaneScreen(t)
	m.Update(&api.PaneUpdate{Pane: 1, Mouse: true})
	m.Update(click(0, 1))
	m.Update(motion(60, 7))
	if len(r.sent) != 0 {
		t.Fatalf("grip press sent %v", r.sent)
	}
	m.Update(release(60, 7))
	if len(r.sent) != 1 || lastCommand(t, r).Op != api.OpSwap {
		t.Fatalf("grip gesture sent %v", r.sent)
	}
}

func TestNoDropZoneOutsideAMove(t *testing.T) {
	m, _ := threePaneScreen(t)
	base := m.View().Content
	m.Update(click(0, 1))
	if m.View().Content != base {
		t.Fatal("grip press changed the canvas before motion")
	}
	m.Update(motion(60, 7))
	if !strings.Contains(plain(m), "swap with Ubuntu") {
		t.Fatal("drag did not show the preview")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.View().Content != base {
		t.Fatal("drop preview remained after cancellation")
	}
}

func TestDelayedModelPickerCancelsMove(t *testing.T) {
	m, r := threePaneScreen(t)
	w := *m.shown()
	w.Panes[1].Kind = api.PaneChat
	m.Update(&api.Layout{Session: "api", Active: w.Index, Windows: []api.WindowInfo{w}})
	m.Update(&api.ChatSnapshot{Pane: 2, Agent: "c1", Conversation: "c1", Mode: "ask", State: api.ChatStateIdle})
	if !sentAuthListRequest(r) || m.modal() {
		t.Fatal("expected a new chat waiting for the key list")
	}
	r.sent = nil
	m.Update(click(0, 1))
	m.Update(motion(60, 7))
	if m.move == nil || m.move.zone.Kind != mouse.SwapZone {
		t.Fatal("expected a pending drop")
	}
	m.Update(&api.AuthList{Providers: []api.ProviderAuth{{Name: "anthropic", Connected: true}}})
	if m.modelPick == nil || m.move != nil {
		t.Errorf("key list opened picker %t and left drag active %t", m.modelPick != nil, m.move != nil)
	}
	m.Update(release(60, 7))
	m.Update(click(1, 7))
	if m.modelPick != nil {
		t.Fatal("click outside the picker did not close it")
	}
	m.Update(release(1, 7))
	for _, msg := range r.sent {
		if cmd, ok := msg.(*api.Command); ok {
			t.Errorf("release after the picker sent a stale command: %+v", cmd)
		}
	}
}

func TestMoveMarkerFollowsDrag(t *testing.T) {
	m, _ := threePaneScreen(t)
	m.Update(click(0, 1))
	if strings.Contains(plain(m), "↔↕") {
		t.Fatal("a press alone showed the marker")
	}
	m.Update(motion(60, 7))
	rows := strings.Split(plain(m), "\n")
	if !strings.Contains(rows[7], "swap with Ubuntu") || !strings.Contains(rows[8], "↔↕") {
		t.Fatal("the marker did not leave the drop label readable")
	}
	m.Update(motion(79, 22))
	rows = strings.Split(plain(m), "\n")
	if !strings.HasSuffix(rows[22], "↔↕ ") {
		t.Fatalf("the marker did not fit to the left of the pointer: %q", rows[22])
	}
	m.Update(release(79, 22))
	if strings.Contains(plain(m), "↔↕") {
		t.Fatal("the drag marker remained after release")
	}
}
