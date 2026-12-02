package skills

import (
	tea "charm.land/bubbletea/v2"
	"fmt"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/internal/client/ui"
	"github.com/emmyfong/snow/pkg/api"
	"strings"
	"testing"
)

func updateModel() *Model {
	m := New(7, theme.Default())
	m.SetSize(80, 24)
	m.SetState(sample())
	m.selected = 1
	m.activate()
	return m
}
func reviewState() api.SkillsState {
	st := sample()
	st.ReviewName = "tui"
	st.Review = []api.SkillFileDiff{{Path: "SKILL.md", Kind: "changed", Before: "Check the style of each file.\nKeep this line.\n", After: "Check the style and the tests of each file.\nKeep this line.\n"}, {Path: "logo.bin", Kind: "binary"}}
	return st
}
func TestUpdateKeepMine(t *testing.T) {
	m := updateModel()
	if m.updateName != "tui" {
		t.Fatal("update box missing")
	}
	if msg := m.Key(tea.Key{Code: tea.KeyEnter}); msg != nil || m.updateName != "" {
		t.Fatalf("keep mine: %+v", msg)
	}
	m = updateModel()
	m.Key(tea.Key{Code: tea.KeyRight})
	m.Key(tea.Key{Code: tea.KeyEnter})
	m.SetState(reviewState())
	m.Key(tea.Key{Code: tea.KeyEscape})
	if m.updateName == "" || m.phase != updateBox {
		t.Fatal("Esc did not return to box")
	}
	m.Key(tea.Key{Code: tea.KeyEscape})
	if m.updateName != "" {
		t.Fatal("Esc did not close box")
	}
}
func TestUpdateButtons(t *testing.T) {
	m := updateModel()
	m.Key(tea.Key{Code: tea.KeyRight})
	msg := m.Key(tea.Key{Code: tea.KeyEnter})
	a, ok := msg.(*api.SidePaneAction)
	if !ok || a.Action != "review" || a.Args["name"] != "tui" {
		t.Fatalf("review: %+v", msg)
	}
	m.SetState(reviewState())
	m.Key(tea.Key{Code: tea.KeyLeft})
	msg = m.Key(tea.Key{Code: tea.KeyEnter})
	a, ok = msg.(*api.SidePaneAction)
	if !ok || a.Action != "replace" || a.Args["name"] != "tui" {
		t.Fatalf("replace: %+v", msg)
	}
	if again := m.Key(tea.Key{Code: tea.KeyEnter}); again != nil {
		t.Fatalf("duplicate replace: %+v", again)
	}
	m = updateModel()
	m.Key(tea.Key{Code: tea.KeyRight})
	m.Key(tea.Key{Code: tea.KeyRight})
	if msg := m.Key(tea.Key{Code: tea.KeyEnter}); msg != nil || m.updateName != "" {
		t.Fatal("Cancel sent an action")
	}
}
func TestUpdateBoxGolden(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {120, 40}} {
		for _, review := range []bool{false, true} {
			t.Run(fmt.Sprintf("%dx%d_review_%v", size[0], size[1], review), func(t *testing.T) {
				m := updateModel()
				m.SetSize(size[0], size[1])
				if review {
					m.choice = 1
					m.updateChoose()
					m.SetState(reviewState())
				}
				view := strings.Join(m.View(), "\n")
				t.Log("\n" + view)
				golden.RequireEqual(t, view)
			})
		}
	}
}

func TestUpdateClicksMatchKeys(t *testing.T) {
	m := updateModel()
	opts := m.updateOptions()
	w, h := ui.Size(ui.ChoiceBox(m.th, opts))
	for _, sp := range ui.ChoiceButtons(opts) {
		if sp.Index == 1 {
			a, ok := m.Click(max((m.width-w)/2, 0)+sp.X, max((m.height-h)/2, 0)+sp.Y).(*api.SidePaneAction)
			if !ok || a.Action != "review" {
				t.Fatalf("review click: %+v", a)
			}
		}
	}
	m.SetState(reviewState())
	opts = m.updateOptions()
	w, h = ui.Size(ui.ChoiceBox(m.th, opts))
	for _, sp := range ui.ChoiceButtons(opts) {
		if sp.Index == 0 {
			a, ok := m.Click(max((m.width-w)/2, 0)+sp.X, max((m.height-h)/2, 0)+sp.Y).(*api.SidePaneAction)
			if !ok || a.Action != "replace" {
				t.Fatalf("replace click: %+v", a)
			}
		}
	}
}

func TestUpdateStaleMouseRelease(t *testing.T) {
	m := updateModel()
	opts := m.updateOptions()
	w, h := ui.Size(ui.ChoiceBox(m.th, opts))
	var click func() api.Message
	for _, sp := range ui.ChoiceButtons(opts) {
		if sp.Index == 1 {
			click = m.PrepareClick(max((m.width-w)/2, 0)+sp.X, max((m.height-h)/2, 0)+sp.Y)
		}
	}
	if click == nil {
		t.Fatal("missing Review button")
	}
	m.SetState(sample())
	if msg := click(); msg != nil {
		t.Fatalf("stale click sent %+v", msg)
	}
}

func TestReviewDefaultsToKeepMine(t *testing.T) {
	m := updateModel()
	m.Key(tea.Key{Code: tea.KeyRight})
	m.Key(tea.Key{Code: tea.KeyEnter})
	m.SetState(reviewState())
	if msg := m.Key(tea.Key{Code: tea.KeyEnter}); msg != nil || m.updateName != "" {
		t.Fatalf("repeated Enter replaced: %+v", msg)
	}
}
func TestClippedReviewCannotReplace(t *testing.T) {
	for _, size := range [][2]int{{22, 20}, {80, 5}} {
		m := updateModel()
		m.Key(tea.Key{Code: tea.KeyRight})
		m.Key(tea.Key{Code: tea.KeyEnter})
		m.SetState(reviewState())
		m.SetSize(size[0], size[1])
		m.choice = 0
		if msg := m.Key(tea.Key{Code: tea.KeyEnter}); msg != nil {
			t.Fatalf("hidden replace at %v: %+v", size, msg)
		}
	}
}
