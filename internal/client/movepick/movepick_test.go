package movepick

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/emmyfong/snow/internal/client/picker"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/pkg/api"
)

func newPicker() *Model {
	return New(1, "dev", []Target{{ID: 2, Name: "api", Kind: api.PaneTerminal}, {ID: 3, Name: "logs", Kind: api.PaneTerminal}})
}

func TestMovePickSteps(t *testing.T) {
	p := newPicker()
	if p.Key(tea.Key{Code: tea.KeyEnter}) != picker.Open || p.second == nil || p.Command() != nil {
		t.Fatal("target choice did not advance to the side list")
	}
	if p.Key(tea.Key{Code: tea.KeyEscape}) != picker.Open || p.second != nil {
		t.Fatal("Esc from step two did not go back")
	}
	if p.Key(tea.Key{Code: tea.KeyEscape}) != picker.Cancelled {
		t.Fatal("Esc from step one did not close the picker")
	}
}

func TestMovePickCommands(t *testing.T) {
	for _, tc := range []struct {
		choice   int
		partner  int
		op, side string
	}{
		{0, 2, api.OpMove, api.DirLeft}, {1, 2, api.OpMove, api.DirRight},
		{2, 2, api.OpMove, api.DirUp}, {3, 2, api.OpMove, api.DirDown},
		{4, 2, api.OpSwap, ""},
		{0, 0, api.OpMove, api.DirLeft}, {1, 0, api.OpMove, api.DirRight},
		{2, 0, api.OpMove, api.DirUp}, {3, 0, api.OpMove, api.DirDown},
	} {
		p := newPicker()
		if tc.partner == 0 {
			p.Key(tea.Key{Code: tea.KeyEnd})
		}
		p.Key(tea.Key{Code: tea.KeyEnter})
		for range tc.choice {
			p.Key(tea.Key{Code: tea.KeyDown})
		}
		if p.Key(tea.Key{Code: tea.KeyEnter}) != picker.Accepted {
			t.Fatal("side was not accepted")
		}
		c := p.Command()
		if c == nil || c.Validate() != nil || c.Target != 1 || c.Op != tc.op || c.With() != tc.partner || c.Args[api.ArgDir] != tc.side {
			t.Errorf("choice %+v sent %+v", tc, c)
		}
	}
}

func TestMovePickClick(t *testing.T) {
	p, th := newPicker(), theme.Default()
	_, x, y := p.View(th, 80, 24)
	if p.Click(th, 80, 24, x+2, y+2) != picker.Open || p.Command() != nil {
		t.Fatal("first click should advance to the side list")
	}
	_, x, y = p.View(th, 80, 24)
	if p.Click(th, 80, 24, x+2, y+5) != picker.Accepted {
		t.Fatal("click did not accept the side")
	}
	if c := p.Command(); c == nil || c.Op != api.OpSwap || c.With() != 3 {
		t.Fatalf("clicked Swap with logs, got %+v", c)
	}
}

func pickerGolden(t *testing.T, cols, rows int, second bool) {
	t.Helper()
	p := newPicker()
	if second {
		p.Key(tea.Key{Code: tea.KeyEnter})
	}
	box, _, _ := p.View(theme.Default(), cols, rows)
	golden.RequireEqual(t, box)
}

func TestMovePickStepOne80x24(t *testing.T)  { pickerGolden(t, 80, 24, false) }
func TestMovePickStepOne120x40(t *testing.T) { pickerGolden(t, 120, 40, false) }
func TestMovePickStepTwo80x24(t *testing.T)  { pickerGolden(t, 80, 24, true) }
func TestMovePickStepTwo120x40(t *testing.T) { pickerGolden(t, 120, 40, true) }
