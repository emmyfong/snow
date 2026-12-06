package session

import (
	"testing"

	"github.com/charmbracelet/x/exp/golden"
	"github.com/emmyfong/snow/pkg/api"
)

func moveGolden(t *testing.T, cols, rows int, move func(*Model, []api.PaneInfo)) {
	t.Helper()
	m := screen(cols, rows)
	m.now = fixedClock
	panes := threePanes(cols, rows)
	m.Update(&api.Layout{Session: "work", Active: 1, Windows: []api.WindowInfo{{Index: 1, Name: "dev", Panes: panes}}})
	fill(m, panes)
	if move != nil {
		move(m, panes)
	}
	golden.RequireEqual(t, m.View().Content)
}

func TestGripGolden80x24(t *testing.T)  { moveGolden(t, 80, 24, nil) }
func TestGripGolden120x40(t *testing.T) { moveGolden(t, 120, 40, nil) }

func moveGoldenSide(m *Model, panes []api.PaneInfo) {
	m.Update(click(0, 1))
	m.Update(motion(panes[1].Rect.X, 2+panes[1].Rect.H/2))
}

func moveGoldenSwap(m *Model, panes []api.PaneInfo) {
	m.Update(click(0, 1))
	m.Update(motion(panes[1].Rect.X+panes[1].Rect.W/2, 2+panes[1].Rect.H/2))
}

func moveGoldenEdge(m *Model, _ []api.PaneInfo) {
	m.Update(click(0, 1))
	m.Update(motion(2, m.rows/2))
}

func TestDropZoneSide80x24(t *testing.T)  { moveGolden(t, 80, 24, moveGoldenSide) }
func TestDropZoneSide120x40(t *testing.T) { moveGolden(t, 120, 40, moveGoldenSide) }
func TestDropZoneSwap80x24(t *testing.T)  { moveGolden(t, 80, 24, moveGoldenSwap) }
func TestDropZoneSwap120x40(t *testing.T) { moveGolden(t, 120, 40, moveGoldenSwap) }
func TestDropZoneEdge80x24(t *testing.T)  { moveGolden(t, 80, 24, moveGoldenEdge) }
func TestDropZoneEdge120x40(t *testing.T) { moveGolden(t, 120, 40, moveGoldenEdge) }
