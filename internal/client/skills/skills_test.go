package skills

import (
	tea "charm.land/bubbletea/v2"
	"fmt"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/pkg/api"
	"os"
	"strings"
	"testing"
)

func sample() api.SkillsState {
	return api.SkillsState{Global: "/home/u/.snow/skills", Project: "/work/snow/.claude/skills", Connection: "/home/u/.snow/connections/demo/claude/skills", Scope: "project", Applies: "Future runtime discovery; existing conversation instructions remain.", Rows: []api.SkillRow{
		{Name: "review", Copy: "same as global", State: "installed"},
		{Name: "tui", Copy: "differs from global", State: "enabled"},
		{Name: "lint", Copy: "project only", State: "observed use"},
		{Name: "notes", Copy: "not copied here", State: "unknown"},
		{Name: "legacy", Copy: "project only", State: "unsupported"},
		{Name: "unsafe", Reason: "symbolic link: notes.txt"},
	}}
}
func drawGolden(t *testing.T, st api.SkillsState, sizes [][2]int) {
	t.Helper()
	for _, size := range sizes {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			m := New(7, theme.Default())
			m.SetSize(size[0], size[1])
			m.SetState(st)
			view := strings.Join(m.View(), "\n")
			if os.Getenv("SNOW_PREVIEW") != "" {
				t.Log("\n" + view)
			}
			golden.RequireEqual(t, view)
		})
	}
}
func TestSkillsPaneGolden(t *testing.T) { drawGolden(t, sample(), [][2]int{{80, 24}, {120, 40}}) }
func TestSkillsPaneSwitchGolden(t *testing.T) {
	st := sample()
	st.Rows[0].Switch = true
	st.Rows[0].On = true
	drawGolden(t, st, [][2]int{{80, 24}, {120, 40}})
}
func TestSkillsPaneNarrowGolden(t *testing.T) { drawGolden(t, sample(), [][2]int{{36, 20}, {22, 20}}) }
func TestSkillsPaneKeysAndClicks(t *testing.T) {
	m := New(7, theme.Default())
	m.SetSize(80, 24)
	st := sample()
	st.Rows[0].Switch = true
	m.SetState(st)
	key := m.Key(tea.Key{Code: tea.KeyEnter})
	click := m.Click(5, m.buttonY())
	a, ok := key.(*api.SidePaneAction)
	if !ok {
		t.Fatalf("key=%+v", key)
	}
	b, ok := click.(*api.SidePaneAction)
	if !ok || a.Action != b.Action || a.Args["name"] != b.Args["name"] {
		t.Fatalf("key=%+v click=%+v", key, click)
	}
}

func TestCopyButtonSendsCopy(t *testing.T) {
	for _, status := range []string{"same as global", "differs from global", "project only", "not copied here"} {
		t.Run(status, func(t *testing.T) {
			m := New(7, theme.Default())
			m.SetSize(80, 24)
			m.SetState(api.SkillsState{Rows: []api.SkillRow{{Name: "demo", Copy: status}}})
			msg := m.Click(2, m.buttonY())
			if status != "not copied here" {
				if msg != nil {
					t.Fatalf("unexpected action: %+v", msg)
				}
				return
			}
			a, ok := msg.(*api.SidePaneAction)
			if !ok || a.Action != "copy" || a.Args["name"] != "demo" {
				t.Fatalf("copy=%+v", msg)
			}
		})
	}
}

func TestSkillsPaneOtherStatesGolden(t *testing.T) {
	for name, st := range map[string]api.SkillsState{"empty": {}, "loading": {Loading: true}, "error": {Notice: "Cannot read the project skills folder."}} {
		st.Global, st.Project, st.Connection = sample().Global, sample().Project, sample().Connection
		st.Scope, st.Applies = sample().Scope, sample().Applies
		t.Run(name, func(t *testing.T) { drawGolden(t, st, [][2]int{{80, 24}, {120, 40}}) })
	}
}

func TestSkillsFolderVisible(t *testing.T) {
	m := New(1, theme.Default())
	m.SetSize(80, 24)
	m.SetState(sample())
	if !strings.Contains(strings.Join(m.View(), "\n"), sample().Global) {
		t.Fatal("global path missing")
	}
	m.SetSize(36, 20)
	if !strings.Contains(strings.Join(m.View(), "\n"), "...") {
		t.Fatal("path truncation has no marker")
	}
}
