package settings

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestListFooterClick(t *testing.T) {
	for _, tc := range []struct {
		name  string
		x     int
		width int
		y     int
		enter bool
		close bool
	}{
		{name: "Tab hint", x: 17, width: 80, y: 21, enter: true},
		{name: "Esc hint", x: 21, width: 80, y: 21, close: true},
		{name: "between hints", x: 20, width: 80, y: 21},
		{name: "after hints", x: 30, width: 80, y: 21},
		{name: "hidden Esc hint", x: 19, width: 28, y: 21},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := &testGroup{}
			m := New([]Group{&testGroup{}, g})
			m.SetSize(tc.width, 24)
			m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
			cmd := m.Update(tea.MouseClickMsg{X: tc.x, Y: tc.y, Button: tea.MouseLeft})
			if m.active != tc.enter || m.selected != 1 || g.updates != 0 || g.leaves != 0 {
				t.Errorf("got active=%v selected=%d updates=%d leaves=%d, want active=%v selected=1 and no group events",
					m.active, m.selected, g.updates, g.leaves, tc.enter)
			}
			if !tc.close {
				if cmd != nil {
					t.Error("click returned an unexpected command")
				}
				return
			}
			if cmd == nil {
				t.Fatal("Esc hint returned no close command")
			}
			if msg := cmd(); msg != (CloseMsg{}) {
				t.Fatalf("Esc hint returned %T, want CloseMsg", msg)
			}
		})
	}
}

func TestGroupFooterClickLeaves(t *testing.T) {
	type leftMsg struct{}
	g := &testGroup{leaveCmd: func() tea.Msg { return leftMsg{} }}
	m := New([]Group{g})
	m.SetSize(120, 40)
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	cmd := m.Update(tea.MouseClickMsg{X: 80, Y: 37, Button: tea.MouseLeft})
	if m.active || g.updates != 0 || g.leaves != 1 {
		t.Errorf("got active=%v updates=%d leaves=%d, want list focus and one Leave", m.active, g.updates, g.leaves)
	}
	if cmd == nil {
		t.Fatal("click returned no Leave command")
	}
	if got := cmd(); got != (leftMsg{}) {
		t.Fatalf("click returned %T, want leftMsg", got)
	}
}
