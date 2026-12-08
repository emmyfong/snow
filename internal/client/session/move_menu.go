package session

import (
	tea "charm.land/bubbletea/v2"
	"github.com/emmyfong/snow/internal/client/movepick"
	"github.com/emmyfong/snow/internal/client/picker"
	"github.com/emmyfong/snow/pkg/api"
)

func (m *Model) openMovePicker() tea.Cmd {
	w, p := m.shown(), m.focused()
	if w == nil || p == nil {
		return nil
	}
	if len(w.Panes) < 2 {
		return m.ShowError("Only one pane in this window.")
	}
	others := make([]movepick.Target, 0, len(w.Panes)-1)
	for _, other := range w.Panes {
		if other.ID != p.ID {
			kind := other.Kind
			if kind == "" {
				kind = api.PaneTerminal
			}
			others = append(others, movepick.Target{ID: other.ID, Name: paneDisplayName(other), Kind: kind})
		}
	}
	pick := movepick.New(p.ID, paneDisplayName(*p), others)
	return m.showOverlay(&overlay{
		pane:  p.ID,
		popup: pick,
		key:   pick.Key,
		click: pick.Click,
		done: func(r picker.Result) tea.Cmd {
			if cmd := pick.Command(); r == picker.Accepted && cmd != nil {
				m.send(cmd)
			}
			return nil
		},
	}, "the move picker")
}
