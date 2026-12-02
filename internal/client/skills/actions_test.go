package skills

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/internal/client/ui"
	"github.com/emmyfong/snow/pkg/api"
)

func TestSkillsPaneIndependentToggle(t *testing.T) {
	for _, copyStatus := range []string{"same as global", "differs from global", "project only", "not copied here"} {
		for _, on := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/on=%v", copyStatus, on), func(t *testing.T) {
				newModel := func() *Model {
					m := New(7, theme.Default())
					m.SetSize(80, 24)
					m.SetState(api.SkillsState{Rows: []api.SkillRow{{Name: "demo", Copy: copyStatus, Switch: true, On: on}}})
					return m
				}
				m := newModel()
				if copyStatus == "differs from global" || copyStatus == "not copied here" {
					m.Key(tea.Key{Code: tea.KeyTab})
				}
				key, ok := m.Key(tea.Key{Code: tea.KeyEnter}).(*api.SidePaneAction)
				if !ok || key.Action != "toggle" || key.Args["name"] != "demo" || key.Args["on"] != fmt.Sprint(!on) {
					t.Fatalf("toggle key=%+v", key)
				}
				m = newModel()
				found := false
				for _, sp := range ui.ButtonRowSpans(m.buttons()) {
					if sp.Index >= len(m.buttons().Choices) || !strings.Contains(m.buttons().Choices[sp.Index], "Toggle") {
						continue
					}
					found = true
					click, ok := m.Click(sp.X+1, m.buttonY()).(*api.SidePaneAction)
					if !ok || click.Action != key.Action || click.Args["on"] != key.Args["on"] {
						t.Fatalf("toggle click=%+v key=%+v", click, key)
					}
				}
				if !found {
					t.Fatal("toggle button missing")
				}
				m = newModel()
				msg := m.Key(tea.Key{Code: tea.KeyEnter})
				switch copyStatus {
				case "differs from global":
					if msg != nil || m.phase != updateBox {
						t.Fatalf("update was replaced by toggle: %+v", msg)
					}
				case "not copied here":
					if a, ok := msg.(*api.SidePaneAction); !ok || a.Action != "copy" {
						t.Fatalf("copy was replaced by toggle: %+v", msg)
					}
				}
			})
		}
	}
}

func TestSkillsPaneActionsGolden(t *testing.T) {
	for _, status := range []string{"differs from global", "not copied here"} {
		t.Run(status, func(t *testing.T) {
			for _, focus := range []string{"file", "toggle"} {
				t.Run(focus, func(t *testing.T) {
					for _, size := range [][2]int{{80, 24}, {120, 40}} {
						t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
							m := New(7, theme.Default())
							m.SetSize(size[0], size[1])
							st := sample()
							st.Rows[0].Copy, st.Rows[0].Switch, st.Rows[0].On = status, true, true
							m.SetState(st)
							if focus == "toggle" {
								m.Key(tea.Key{Code: tea.KeyTab})
							}
							view := strings.Join(m.View(), "\n")
							t.Log("\n" + view)
							golden.RequireEqual(t, view)
						})
					}
				})
			}
		})
	}
}

func TestSkillsPaneNarrowActionsGolden(t *testing.T) {
	st := sample()
	st.Rows[0].Copy, st.Rows[0].Switch, st.Rows[0].On = "differs from global", true, true
	drawGolden(t, st, [][2]int{{24, 24}, {36, 24}})
}

func TestSkillsPaneActionFocusVisible(t *testing.T) {
	m := New(7, theme.Default())
	m.SetSize(80, 24)
	m.SetState(api.SkillsState{Rows: []api.SkillRow{{Name: "demo", Copy: "differs from global", Switch: true}}})
	m.Key(tea.Key{Code: tea.KeyRight})
	if row := ansi.Strip(m.View()[m.buttonY()]); !strings.Contains(row, m.th.Glyphs.Pointer+"Toggle") {
		t.Fatalf("toggle has no visible focus: %q", row)
	}
	m.Key(tea.Key{Code: tea.KeyLeft})
	if row := ansi.Strip(m.View()[m.buttonY()]); !strings.Contains(row, m.th.Glyphs.Pointer+"Update") {
		t.Fatalf("update has no visible focus: %q", row)
	}
}

func TestSkillsPaneNarrowActions(t *testing.T) {
	for _, width := range []int{24, 28, 36} {
		m := New(7, theme.Default())
		m.SetSize(width, 24)
		m.SetState(api.SkillsState{Rows: []api.SkillRow{{Name: "demo", Copy: "differs from global", Switch: true}}})
		view := ansi.Strip(strings.Join(m.View(), "\n"))
		for _, label := range []string{"Update", "Toggle", "Refresh"} {
			if !strings.Contains(view, label) {
				t.Fatalf("width=%d hides %s:\n%s", width, label, view)
			}
		}
		for row, buttons := range m.buttonRows() {
			for _, sp := range ui.ButtonRowSpans(buttons) {
				if sp.Index == len(buttons.Choices) {
					msg, ok := m.Click(sp.X+1, m.buttonY()+row).(*api.SidePaneAction)
					if !ok || msg.Action != "refresh" {
						t.Fatalf("width=%d refresh click=%+v", width, msg)
					}
				}
			}
		}
	}
}

func TestSkillsPaneActionAfterStateChange(t *testing.T) {
	m := New(7, theme.Default())
	m.SetSize(80, 24)
	m.SetState(api.SkillsState{Rows: []api.SkillRow{{Name: "demo", Copy: "not copied here", Switch: true}}})
	m.Key(tea.Key{Code: tea.KeyRight})
	m.SetState(api.SkillsState{Rows: []api.SkillRow{{Name: "demo", Copy: "not copied here"}}})
	if a, ok := m.Key(tea.Key{Code: tea.KeyEnter}).(*api.SidePaneAction); !ok || a.Action != "copy" {
		t.Fatalf("removed toggle left stale action focus: %+v", a)
	}
}
