package newsession

import (
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/pkg/api"
	"strings"
	"testing"
)

var testEnvironments = []api.Environment{{Label: "This machine", Profile: "PowerShell"}, {Label: "WSL Ubuntu", Profile: "Ubuntu", Distro: "Ubuntu"}}

func TestEnvironmentRowShowsWithTwoOrMore(t *testing.T) {
	for count := 0; count <= 2; count++ {
		m := New("/work")
		m.SetEnvironments(testEnvironments[:count], 0)
		box, _, _ := m.View(theme.Default(), 80, 24)
		if got := strings.Contains(ansi.Strip(box), "Environment"); got != (count > 1) {
			t.Errorf("count %d: visible=%v", count, got)
		}
	}
}
func TestEnvironmentPrefillSelects(t *testing.T) {
	m := New("/work")
	m.SetEnvironments(testEnvironments, 1)
	if m.Choice().Profile != "Ubuntu" {
		t.Fatal(m.Choice())
	}
	m.Key(tea.Key{Code: 'x', Text: "x"})
	if m.Choice().Profile != "Ubuntu" {
		t.Fatal("editing folder changed environment")
	}
}
func TestChoiceCarriesProfile(t *testing.T) {
	m := New("/work")
	m.SetEnvironments(testEnvironments, 0)
	if m.Choice().Profile != "PowerShell" {
		t.Fatal(m.Choice())
	}
}
func TestEnvironmentRowKeys(t *testing.T) {
	m := New("/work")
	m.SetEnvironments(testEnvironments, 0)
	m.Key(tea.Key{Code: tea.KeyTab})
	m.Key(tea.Key{Code: tea.KeyDown})
	if m.Choice().Profile != "Ubuntu" {
		t.Fatal(m.Choice())
	}
	m.Key(tea.Key{Code: tea.KeyUp})
	if m.Choice().Profile != "PowerShell" {
		t.Fatal(m.Choice())
	}
}
func TestEnvironmentTabOrder(t *testing.T) {
	for _, count := range []int{1, 2} {
		m := New("/work")
		m.SetEnvironments(testEnvironments[:count], 0)
		fields := 3
		if count > 1 {
			fields = 4
		}
		for range fields {
			m.Key(tea.Key{Code: tea.KeyTab})
		}
		m.Key(tea.Key{Code: 'x', Text: "x"})
		if m.Choice().Folder != "/workx" {
			t.Fatalf("%d options: tab did not return to folder", count)
		}
		m.Key(tea.Key{Code: tea.KeyTab, Mod: tea.ModShift})
		m.Key(tea.Key{Code: tea.KeyDown})
		if m.Choice().Layout != "ide" {
			t.Fatalf("reverse tab did not focus layout")
		}
	}
}
func TestNewSessionMouseParityWithEnvironment(t *testing.T) {
	key, mouse := New("/work"), New("/work")
	for _, m := range []*Model{key, mouse} {
		m.SetEnvironments(testEnvironments, 0)
	}
	key.Key(tea.Key{Code: tea.KeyTab})
	key.Key(tea.Key{Code: tea.KeyDown})
	box, x, y := mouse.View(theme.Default(), 80, 24)
	lines := strings.Split(ansi.Strip(box), "\n")
	for row, line := range lines {
		if col := strings.Index(line, "WSL Ubuntu"); col >= 0 {
			mouse.Click(theme.Default(), 80, 24, x+col, y+row)
		}
	}
	if key.Choice() != mouse.Choice() {
		t.Fatalf("key %+v, mouse %+v", key.Choice(), mouse.Choice())
	}
}
func TestNewSessionEnvironmentGolden80x24(t *testing.T)  { environmentGolden(t, 80, 24) }
func TestNewSessionEnvironmentGolden120x40(t *testing.T) { environmentGolden(t, 120, 40) }
func environmentGolden(t *testing.T, cols, rows int) {
	m := New(`\\wsl.localhost\Ubuntu\home\user\api`)
	m.SetEnvironments(testEnvironments, 1)
	m.SetRuntimes(nil)
	box, _, _ := m.View(theme.Default(), cols, rows)
	golden.RequireEqual(t, box)
}
