package newsession

import (
	"testing"

	"github.com/charmbracelet/x/exp/golden"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/pkg/api"
)

func TestStartLabel(t *testing.T) {
	for _, tt := range []struct{ program, distro, want string }{
		{"Shell", "", "Shell"}, {"Shell", "Ubuntu", "Shell in Ubuntu"}, {"Claude Code", "", "Claude Code"}, {"Claude Code", "Ubuntu", "Claude Code in Ubuntu"},
	} {
		if got := startLabel(tt.program, tt.distro); got != tt.want {
			t.Errorf("startLabel(%q,%q)=%q", tt.program, tt.distro, got)
		}
	}
}
func TestStartWithLabelsFollowEnvironment(t *testing.T) {
	m := New("/work")
	m.SetEnvironments(testEnvironments, 1)
	m.SetRuntimes([]api.RuntimeConnection{{ID: "ready", Status: api.RuntimeStatusSignedIn, Ready: true}})
	items := m.startItems()
	if len(items) != 2 || items[0].Cols[0] != "Shell in Ubuntu" || items[1].Cols[0] != "Claude Code in Ubuntu" {
		t.Fatal(items)
	}
	m.SetEnvironments(testEnvironments, 0)
	items = m.startItems()
	if items[0].Cols[0] != "Shell" || items[1].Cols[0] != "Claude Code" {
		t.Fatal(items)
	}
}

func TestNewSessionEnvironmentClaudeGolden80x24(t *testing.T)  { environmentClaudeGolden(t, 80, 24) }
func TestNewSessionEnvironmentClaudeGolden120x40(t *testing.T) { environmentClaudeGolden(t, 120, 40) }
func environmentClaudeGolden(t *testing.T, cols, rows int) {
	m := New(`\\wsl.localhost\Ubuntu\home\user\api`)
	m.SetEnvironments(testEnvironments, 1)
	m.SetRuntimes([]api.RuntimeConnection{{ID: "ready", Status: api.RuntimeStatusSignedIn, Ready: true}})
	box, _, _ := m.View(theme.Default(), cols, rows)
	golden.RequireEqual(t, box)
}
