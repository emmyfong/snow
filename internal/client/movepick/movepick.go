// Package movepick lets the user move a pane by choosing a target and a side.
package movepick

import (
	tea "charm.land/bubbletea/v2"
	"github.com/emmyfong/snow/internal/client/listpick"
	"github.com/emmyfong/snow/internal/client/mouse"
	"github.com/emmyfong/snow/internal/client/picker"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/internal/client/ui"
	"github.com/emmyfong/snow/pkg/api"
)

// Target is a pane the moved pane can land beside.
type Target struct {
	ID   int
	Name string
	Kind string
}

// Model holds the two steps of choosing a pane move.
type Model struct {
	moved     int
	movedName string
	targets   []Target
	first     *listpick.Model
	second    *listpick.Model
	zones     []mouse.Zone
	command   *api.Command
}

// New returns a picker for moving moved beside one of the other panes or to
// a window edge.
func New(moved int, movedName string, others []Target) *Model {
	m := &Model{moved: moved, movedName: ui.PlainLine(movedName)}
	m.first = listpick.New("Move pane: where", []ui.Hint{{Key: "Enter", Desc: "next"}, {Key: "Esc", Desc: "close"}})
	rows := make([][]string, 0, len(others)+1)
	for _, t := range others {
		if t.ID <= 0 || t.ID == moved {
			continue
		}
		t.Name = ui.PlainLine(t.Name)
		t.Kind = ui.PlainLine(t.Kind)
		m.targets = append(m.targets, t)
		rows = append(rows, []string{t.Name, t.Kind})
	}
	m.first.SetRows(append(rows, []string{"Whole window"}))
	return m
}

func (m *Model) active() *listpick.Model {
	if m.second != nil {
		return m.second
	}
	return m.first
}

// Key handles keyboard navigation and advances or finishes the move.
func (m *Model) Key(k tea.Key) picker.Result {
	if k.Code == tea.KeyEscape && m.second != nil {
		m.second = nil
		return picker.Open
	}
	return m.choose(m.active().Key(k))
}

// Click handles a left click in the picker.
func (m *Model) Click(th theme.Theme, cols, rows, x, y int) picker.Result {
	return m.choose(m.active().Click(th, cols, rows, x, y))
}

// View places the current step in the window.
func (m *Model) View(th theme.Theme, cols, rows int) (string, int, int) {
	return m.active().View(th, cols, rows)
}

// Command returns the chosen command after acceptance, or nil.
func (m *Model) Command() *api.Command { return m.command }

func (m *Model) choose(r picker.Result) picker.Result {
	if r != picker.Accepted {
		return r
	}
	if m.second != nil {
		m.command = m.zones[m.second.Selected()].Command(m.moved)
		return picker.Accepted
	}
	m.second = listpick.New("Move "+m.movedName+": where", []ui.Hint{{Key: "Enter", Desc: "move"}, {Key: "Esc", Desc: "back"}})
	m.zones = nil
	var rows [][]string
	add := func(label string, kind mouse.ZoneKind, target int, side string) {
		rows = append(rows, []string{label})
		m.zones = append(m.zones, mouse.Zone{Kind: kind, Target: target, Side: side})
	}
	if i := m.first.Selected(); i < len(m.targets) {
		t := m.targets[i]
		add("Left of "+t.Name, mouse.SideZone, t.ID, api.DirLeft)
		add("Right of "+t.Name, mouse.SideZone, t.ID, api.DirRight)
		add("Above "+t.Name, mouse.SideZone, t.ID, api.DirUp)
		add("Below "+t.Name, mouse.SideZone, t.ID, api.DirDown)
		add("Swap with "+t.Name, mouse.SwapZone, t.ID, "")
	} else {
		add("Left edge", mouse.EdgeZone, 0, api.DirLeft)
		add("Right edge", mouse.EdgeZone, 0, api.DirRight)
		add("Top edge", mouse.EdgeZone, 0, api.DirUp)
		add("Bottom edge", mouse.EdgeZone, 0, api.DirDown)
	}
	m.second.SetRows(rows)
	return picker.Open
}
