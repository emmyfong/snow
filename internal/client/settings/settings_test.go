package settings

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/emmyfong/snow/internal/client/settings/panegroup"
	"github.com/emmyfong/snow/internal/client/settings/themegroup"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/internal/config"
)

type testGroup struct {
	content  string
	updates  int
	leaves   int
	leaveCmd tea.Cmd
}

func (g *testGroup) Title() string { return "Test group" }

func (g *testGroup) Update(tea.Msg) tea.Cmd {
	g.updates++
	return nil
}

func (g *testGroup) Leave() tea.Cmd {
	g.leaves++
	return g.leaveCmd
}

func (g *testGroup) View(theme.Theme, int, int) string { return g.content }

func TestGroupEscLeavesGroupFirst(t *testing.T) {
	g := &testGroup{}
	m := New([]Group{g})
	m.SetSize(80, 24)
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if !m.active {
		t.Fatal("Enter did not focus the group")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.active || g.leaves != 1 || g.updates != 1 {
		t.Fatalf("after Esc active=%v leaves=%d updates=%d, want list focus and one Leave", m.active, g.leaves, g.updates)
	}
	cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if cmd == nil {
		t.Fatal("Esc on the group list returned no CloseMsg command")
	}
	if _, ok := cmd().(CloseMsg); !ok {
		t.Fatalf("Esc on the group list returned %T, want CloseMsg", cmd())
	}
}

func TestGroupShownWithoutEnter(t *testing.T) {
	first := &testGroup{content: "First group contents"}
	second := &testGroup{content: "Second group contents"}
	m := New([]Group{first, second})
	m.SetSize(80, 24)

	for _, step := range []struct {
		key        rune
		show, hide string
	}{
		{tea.KeyUp, first.content, second.content},
		{tea.KeyDown, second.content, first.content},
		{tea.KeyUp, first.content, second.content},
	} {
		m.Update(tea.KeyPressMsg{Code: step.key})
		view := m.View().Content
		if m.active || !strings.Contains(view, step.show) || strings.Contains(view, step.hide) {
			t.Fatalf("after %v, active=%v; want %q shown and %q hidden:\n%s", step.key, m.active, step.show, step.hide, view)
		}
	}
}

func TestNoSelectPromptText(t *testing.T) {
	m := New([]Group{&testGroup{content: "Group contents"}})
	m.SetSize(80, 24)
	if strings.Contains(m.View().Content, "Select a group and press Enter.") {
		t.Fatal("list focus still shows the old prompt")
	}
}

func TestListMoveDoesNotLeave(t *testing.T) {
	first, second := &testGroup{}, &testGroup{}
	m := New([]Group{first, second})
	m.SetSize(80, 24)

	for _, key := range []rune{tea.KeyDown, tea.KeyUp} {
		if cmd := m.Update(tea.KeyPressMsg{Code: key}); cmd != nil {
			t.Fatalf("list navigation returned a command for %v", key)
		}
		m.View()
	}
	for i, g := range []*testGroup{first, second} {
		if g.updates != 0 || g.leaves != 0 {
			t.Errorf("group %d: got %d updates and %d leaves, want zero of each", i, g.updates, g.leaves)
		}
	}
}

func TestTabEntersGroup(t *testing.T) {
	g := &testGroup{}
	m := New([]Group{g})
	cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	if !m.active || g.updates != 0 || g.leaves != 0 || cmd != nil {
		t.Fatalf("after Tab: active=%v updates=%d leaves=%d cmd=%v, want group focus only",
			m.active, g.updates, g.leaves, cmd != nil)
	}
}

func TestTabOnEmptySettingsKeepsListFocus(t *testing.T) {
	m := New(nil)
	if cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyTab}); m.active || cmd != nil {
		t.Fatal("Tab changed focus or returned a command on empty Settings")
	}
}

func TestTabLeavesGroup(t *testing.T) {
	type leftMsg struct{}
	g := &testGroup{leaveCmd: func() tea.Msg { return leftMsg{} }}
	m := New([]Group{g})
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

	cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	if m.active || g.updates != 0 || g.leaves != 1 {
		t.Fatalf("after Tab: active=%v updates=%d leaves=%d, want list focus and one Leave",
			m.active, g.updates, g.leaves)
	}
	if cmd == nil {
		t.Fatal("Tab returned no Leave command")
	}
	if got := cmd(); got != (leftMsg{}) {
		t.Fatalf("Tab command returned %T, want leftMsg", got)
	}
}

func TestModifiedTabKeepsFocus(t *testing.T) {
	g := &testGroup{}
	m := New([]Group{g})
	for _, mod := range []tea.KeyMod{tea.ModShift, tea.ModAlt, tea.ModCtrl} {
		m.Update(tea.KeyPressMsg{Code: tea.KeyTab, Mod: mod})
		if m.active {
			t.Fatalf("Tab with modifier %v focused the group", mod)
		}
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	for _, mod := range []tea.KeyMod{tea.ModShift, tea.ModAlt, tea.ModCtrl} {
		m.Update(tea.KeyPressMsg{Code: tea.KeyTab, Mod: mod})
		if !m.active || g.leaves != 0 {
			t.Fatalf("Tab with modifier %v left the group", mod)
		}
	}
}

func TestEnterStillEntersGroup(t *testing.T) {
	m := New([]Group{&testGroup{}})
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if !m.active {
		t.Fatal("Enter did not focus the group")
	}
}

func TestFooterNamesTab(t *testing.T) {
	m := New([]Group{&testGroup{}})
	m.SetSize(80, 24)
	const listHint = "Tab to group   Esc close"
	const groupHint = "Tab or Esc back to groups"
	if view := ansi.Strip(m.View().Content); !strings.Contains(view, listHint) || strings.Contains(view, groupHint) {
		t.Errorf("want only the list focus hint %q", listHint)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if view := ansi.Strip(m.View().Content); !strings.Contains(view, groupHint) || strings.Contains(view, listHint) {
		t.Errorf("want only the group focus hint %q", groupHint)
	}
}

func TestSettingsListFocusedGolden80x24(t *testing.T) {
	settingsFocusGolden(t, 80, 24, false)
}

func TestSettingsListFocusedGolden120x40(t *testing.T) {
	settingsFocusGolden(t, 120, 40, false)
}

func TestSettingsGroupFocusedGolden80x24(t *testing.T) {
	settingsFocusGolden(t, 80, 24, true)
}

func TestSettingsGroupFocusedGolden120x40(t *testing.T) {
	settingsFocusGolden(t, 120, 40, true)
}

func settingsFocusGolden(t *testing.T, cols, rows int, focusGroup bool) {
	t.Helper()
	cfg := config.Defaults()
	m := New([]Group{
		themegroup.New(theme.Default()),
		panegroup.NewProfiles(cfg),
		panegroup.NewScrollback(cfg),
	})
	m.SetSize(cols, rows)
	if focusGroup {
		m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	}
	golden.RequireEqual(t, m.View().Content)
}

func TestSettingsThemeGroupGolden80x24(t *testing.T) {
	themeVisibleGolden(t, 80, 24)
}

func TestSettingsThemeGroupGolden120x40(t *testing.T) {
	themeVisibleGolden(t, 120, 40)
}

func themeVisibleGolden(t *testing.T, cols, rows int) {
	t.Helper()
	m := New([]Group{themegroup.New(theme.Default())})
	m.SetSize(cols, rows)
	golden.RequireEqual(t, m.View().Content)
}

func TestSettingsEmptyGolden80x24(t *testing.T) {
	settingsGolden(t, 80, 24)
}

func TestSettingsEmptyGolden120x40(t *testing.T) {
	settingsGolden(t, 120, 40)
}

func settingsGolden(t *testing.T, cols, rows int) {
	t.Helper()
	m := New(nil)
	m.SetTheme(theme.Default())
	m.SetSize(cols, rows)
	golden.RequireEqual(t, m.View().Content)
}
