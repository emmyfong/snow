package session

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/emmyfong/snow/internal/client/ui"
	"github.com/emmyfong/snow/pkg/api"
)

func TestMovePaneSendsTheChosenCommand(t *testing.T) {
	m, r := threePaneScreen(t)
	m.openMenu(5, 5)
	for range 8 {
		m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.over == nil || len(r.sent) != 0 {
		t.Fatalf("menu did not open the move picker: sent %v", r.sent)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.over == nil || len(r.sent) != 0 {
		t.Fatalf("choosing target completed the move: sent %v", r.sent)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	c := lastCommand(t, r)
	if m.over != nil || len(r.sent) != 1 || c.Op != api.OpMove || c.Target != 2 || c.With() != 1 || c.Args[api.ArgDir] != api.DirLeft {
		t.Fatalf("picker sent %+v; messages %v", c, r.sent)
	}
}

func TestMovePaneWithOnePaneShowsANote(t *testing.T) {
	m, r := threePaneScreen(t)
	w := *m.shown()
	w.Panes = w.Panes[:1]
	m.Update(&api.Layout{Session: "work", Active: w.Index, Windows: []api.WindowInfo{w}})
	m.run("move-pane", tea.Key{})
	if m.over != nil || m.message != "Only one pane in this window." || len(r.sent) != 0 {
		t.Fatalf("single pane: overlay=%v, message=%q, sent=%v", m.over, m.message, r.sent)
	}
}

func TestWindowMenuMovesPane(t *testing.T) {
	m, r := threePaneScreen(t)
	_, spans := ui.WindowBarRow(m.theme, m.windowBarOptions())
	for _, span := range spans {
		if span.Kind == ui.TopBarMenu {
			m.Update(click(span.X, 0))
		}
	}
	if m.menu == nil || !strings.Contains(plain(m), "Move pane...") {
		t.Fatal("the top-right menu does not show Move pane")
	}
	_, x, y := m.menu.View(m.theme, m.cols, m.windowRows())
	m.Update(click(x+1, y+m.areaTop()+4))
	if m.menu != nil || m.over == nil || len(r.sent) != 0 {
		t.Fatalf("Move pane did not open the picker: menu=%v, picker=%v, sent=%v", m.menu != nil, m.over != nil, r.sent)
	}
	m.Update(enter)
	m.Update(enter)
	c := lastCommand(t, r)
	if c.Op != api.OpMove || c.Target != 2 || c.With() != 1 {
		t.Fatalf("picker sent %+v, want move pane 2 beside pane 1", c)
	}
}
