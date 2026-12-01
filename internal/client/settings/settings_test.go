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

func TestListFocusShowsPaneSettings(t *testing.T) {
	m := settingsWithGroups()
	m.SetSize(80, 24)
	for _, want := range []string{"Default profile", "[scrollback] lines"} {
		cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		if m.active || cmd != nil || !strings.Contains(m.View().Content, want) {
			t.Errorf("Down should show %q in the details while the list keeps focus", want)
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

func TestSettingsKeyRouting(t *testing.T) {
	type leftMsg struct{}
	for _, tc := range []struct {
		name                    string
		key                     tea.KeyPressMsg
		startActive, wantActive bool
		updates, leaves         int
	}{
		{"Tab from list", tea.KeyPressMsg{Code: tea.KeyTab}, false, true, 0, 0},
		{"Tab from group", tea.KeyPressMsg{Code: tea.KeyTab}, true, false, 0, 1},
		{"Caps Lock from list", tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModCapsLock}, false, true, 0, 0},
		{"Caps Lock from group", tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModCapsLock}, true, false, 0, 1},
		{"Num Lock from list", tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModNumLock}, false, true, 0, 0},
		{"Num Lock from group", tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModNumLock}, true, false, 0, 1},
		{"Scroll Lock from list", tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModScrollLock}, false, true, 0, 0},
		{"Scroll Lock from group", tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModScrollLock}, true, false, 0, 1},
		{"Shift+Tab from list", tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}, false, false, 0, 0},
		{"Shift+Tab with lock from group", tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift | tea.ModCapsLock}, true, true, 1, 0},
		{"Alt+Tab from list", tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModAlt}, false, false, 0, 0},
		{"Alt+Tab from group", tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModAlt}, true, true, 1, 0},
		{"Ctrl+Tab from list", tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModCtrl}, false, false, 0, 0},
		{"Ctrl+Tab from group", tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModCtrl}, true, true, 1, 0},
		{"Enter from list", tea.KeyPressMsg{Code: tea.KeyEnter}, false, true, 0, 0},
		{"Enter from group", tea.KeyPressMsg{Code: tea.KeyEnter}, true, true, 1, 0},
		{"Down from list", tea.KeyPressMsg{Code: tea.KeyDown}, false, false, 0, 0},
		{"Down from group", tea.KeyPressMsg{Code: tea.KeyDown}, true, true, 1, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := &testGroup{leaveCmd: func() tea.Msg { return leftMsg{} }}
			m := New([]Group{g})
			m.active = tc.startActive

			cmd := m.Update(tc.key)
			if m.active != tc.wantActive || g.updates != tc.updates || g.leaves != tc.leaves {
				t.Errorf("got active=%v updates=%d leaves=%d, want active=%v updates=%d leaves=%d",
					m.active, g.updates, g.leaves, tc.wantActive, tc.updates, tc.leaves)
			}
			if tc.leaves == 0 {
				if cmd != nil {
					t.Error("got a command without leaving the group")
				}
				return
			}
			if cmd == nil {
				t.Fatal("got no Leave command")
			}
			if got := cmd(); got != (leftMsg{}) {
				t.Fatalf("command returned %T, want leftMsg", got)
			}
		})
	}
}

func TestTabOnEmptySettingsKeepsListFocus(t *testing.T) {
	m := New(nil)
	if cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyTab}); m.active || cmd != nil {
		t.Fatal("Tab changed focus or returned a command on empty Settings")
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
	m := settingsWithGroups()
	m.SetSize(cols, rows)
	if focusGroup {
		m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	}
	golden.RequireEqual(t, m.View().Content)
}

func settingsWithGroups() *Model {
	cfg := config.Defaults()
	return New([]Group{
		themegroup.New(theme.Default()),
		panegroup.NewProfiles(cfg),
		panegroup.NewScrollback(cfg),
	})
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
