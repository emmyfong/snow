package session

import (
	"testing"

	"github.com/charmbracelet/x/exp/golden"
	"github.com/emmyfong/snow/pkg/api"
)

func TestFirstShellGolden80x24(t *testing.T)  { firstShellGolden(t, 80, 24) }
func TestFirstShellGolden120x40(t *testing.T) { firstShellGolden(t, 120, 40) }

func firstShellGolden(t *testing.T, cols, rows int) {
	m := screen(cols, rows)
	m.SetPendingShell()
	m.Update(&api.Layout{Session: "0", Active: 0, Windows: []api.WindowInfo{{
		Index: 0, Name: "bash", Panes: []api.PaneInfo{{
			ID: 1, Kind: api.PaneTerminal, Profile: "bash", Folder: "/work", Focused: true,
			Rect: api.Rect{Y: 1, W: cols, H: rows - 3},
		}},
	}}})
	m.Update(&api.PaneUpdate{Pane: 1, Lines: []api.LineUpdate{{Row: 0, Text: "$ "}}, Cursor: &api.Cursor{X: 2, Y: 0, Visible: true}})
	golden.RequireEqual(t, m.View().Content)
}
