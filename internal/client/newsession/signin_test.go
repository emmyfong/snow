package newsession

import (
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/internal/client/ui"
	"github.com/emmyfong/snow/pkg/api"
	"strings"
	"testing"
)

func TestSignInLineShownWhenNotReady(t *testing.T) {
	m := New("/work")
	m.SetRuntimes(nil)
	box, _, _ := m.View(theme.Default(), 80, 24)
	if !strings.Contains(ansi.Strip(box), "Claude Code is not signed in. Use /login in a chat.") || len(m.startItems()) != 1 {
		t.Fatal(ansi.Strip(box))
	}
}
func TestSignInLineWordsByState(t *testing.T) {
	for _, tt := range []struct {
		list []api.RuntimeConnection
		want string
	}{
		{nil, "not signed in. Use /login in a chat."},
		{[]api.RuntimeConnection{{Status: api.RuntimeStatusSignedOut}, {Status: api.RuntimeStatusSignedOut}}, "not signed in. Use /login in a chat."},
		{[]api.RuntimeConnection{{Status: api.RuntimeStatusUnknown, Reason: "private reason"}}, "not ready. Open /login in a chat to see why."},
		{[]api.RuntimeConnection{{Status: api.RuntimeStatusSignedIn}}, "not ready. Open /login in a chat to see why."},
		{[]api.RuntimeConnection{{Status: api.RuntimeStatusKeySaved}}, "not ready. Open /login in a chat to see why."},
		{[]api.RuntimeConnection{{Status: api.RuntimeStatusBlocked, Reason: "policy"}}, "not ready. Open /login in a chat to see why."},
	} {
		for _, wsl := range []bool{false, true} {
			m := New("/work")
			if wsl {
				m.SetEnvironments(testEnvironments, 1)
			}
			m.SetRuntimes(tt.list)
			box, _, _ := m.View(theme.Default(), 80, 24)
			got := ansi.Strip(box)
			program := "Claude Code"
			if wsl {
				program += " in Ubuntu"
			}
			if !strings.Contains(got, program+" is "+tt.want) || strings.Contains(got, "private reason") {
				t.Errorf("list %+v, view:\n%s", tt.list, got)
			}
		}
	}
}
func TestSignInLineHiddenBeforeList(t *testing.T) {
	m := New("/work")
	box, _, _ := m.View(theme.Default(), 80, 24)
	if strings.Contains(ansi.Strip(box), "Claude Code") {
		t.Fatal(ansi.Strip(box))
	}
}
func TestSignInLineHiddenWhenShort(t *testing.T) {
	for _, size := range [][2]int{{80, 15}, {40, 24}} {
		m := New("/work")
		m.SetSize(size[0], size[1])
		m.SetRuntimes(nil)
		box, _, _ := m.View(theme.Default(), size[0], size[1])
		_, height := ui.Size(box)
		if box == "" || strings.Contains(ansi.Strip(box), "Claude Code") || height > size[1] {
			t.Fatalf("size %v view:\n%s", size, ansi.Strip(box))
		}
	}
}
func TestReadyClaudeFitsEnvironmentHeight(t *testing.T) {
	for _, ready := range []bool{false, true} {
		m := New("/work")
		m.SetEnvironments(testEnvironments, 1)
		var list []api.RuntimeConnection
		if ready {
			list = []api.RuntimeConnection{{ID: "ready", Status: api.RuntimeStatusSignedIn, Ready: true}}
		}
		m.SetRuntimes(list)
		for rows := 19; rows <= 20; rows++ {
			m.SetSize(80, rows)
			box, _, _ := m.View(theme.Default(), 80, rows)
			if box == "" || strings.Contains(ansi.Strip(box), "Claude Code") != (rows == 20) {
				t.Fatalf("ready=%v rows=%d view:\n%s", ready, rows, ansi.Strip(box))
			}
		}
	}
}
func TestSignInLineMouseParity(t *testing.T) {
	key, mouse := New("/work"), New("/work")
	for _, m := range []*Model{key, mouse} {
		m.SetEnvironments(testEnvironments, 1)
		m.SetRuntimes(nil)
	}
	for range 3 {
		key.Key(tea.Key{Code: tea.KeyTab})
	}
	key.Key(tea.Key{Code: tea.KeyDown})
	box, x, y := mouse.View(theme.Default(), 80, 24)
	for row, line := range strings.Split(ansi.Strip(box), "\n") {
		if col := strings.Index(line, "ide"); col >= 0 {
			mouse.Click(theme.Default(), 80, 24, x+col, y+row)
			break
		}
	}
	if key.Choice() != mouse.Choice() {
		t.Fatalf("key %+v, mouse %+v", key.Choice(), mouse.Choice())
	}
}
func TestNewSessionSignInGolden80x24(t *testing.T)   { signInGolden(t, 80, 24, false, true) }
func TestNewSessionSignInGolden120x40(t *testing.T)  { signInGolden(t, 120, 40, false, true) }
func TestNewSessionUnreadyGolden80x24(t *testing.T)  { signInGolden(t, 80, 24, true, false) }
func TestNewSessionUnreadyGolden120x40(t *testing.T) { signInGolden(t, 120, 40, true, false) }
func TestNewSessionShortGolden80x15(t *testing.T)    { signInGolden(t, 80, 15, false, false) }
func TestNewSessionNarrowGolden40x24(t *testing.T)   { signInGolden(t, 40, 24, false, false) }
func signInGolden(t *testing.T, cols, rows int, unready, wsl bool) {
	m := New("/work/api")
	if wsl {
		m.SetEnvironments(testEnvironments, 1)
	}
	var list []api.RuntimeConnection
	if unready {
		list = []api.RuntimeConnection{{Status: api.RuntimeStatusUnknown, Reason: "private"}}
	}
	m.SetRuntimes(list)
	box, _, _ := m.View(theme.Default(), cols, rows)
	golden.RequireEqual(t, box)
}

func TestResetRuntimesHidesLineUntilReply(t *testing.T) {
	m := New("/work")
	m.SetRuntimes(nil)
	m.ResetRuntimes()
	box, _, _ := m.View(theme.Default(), 80, 24)
	if strings.Contains(ansi.Strip(box), "Claude Code") {
		t.Fatal(ansi.Strip(box))
	}
	m.SetRuntimes([]api.RuntimeConnection{{ID: "ready", Status: api.RuntimeStatusSignedIn, Ready: true}})
	m.Key(tea.Key{Code: tea.KeyTab})
	m.Key(tea.Key{Code: tea.KeyDown})
	m.ResetRuntimes()
	if m.Choice().Start != StartShell || m.Choice().Connection != "" {
		t.Fatal(m.Choice())
	}
}

func TestEnvironmentNoAnswerFitsShortDialog(t *testing.T) {
	m := New("/work")
	m.SetSize(80, 15)
	m.SetEnvironmentNoAnswer()
	box, _, _ := m.View(theme.Default(), 80, 15)
	if box == "" || !strings.Contains(ansi.Strip(box), "Snow did not answer") {
		t.Fatal(ansi.Strip(box))
	}
}

func TestNewSessionLoadingGolden80x24(t *testing.T)  { loadingGolden(t, 80, 24) }
func TestNewSessionLoadingGolden120x40(t *testing.T) { loadingGolden(t, 120, 40) }
func loadingGolden(t *testing.T, cols, rows int) {
	box, _, _ := New("/work/api").View(theme.Default(), cols, rows)
	golden.RequireEqual(t, box)
}

func TestNewSessionReadyShortGolden80x19(t *testing.T) {
	m := New("/work/api")
	m.SetEnvironments(testEnvironments, 1)
	m.SetRuntimes([]api.RuntimeConnection{{ID: "ready", Status: api.RuntimeStatusSignedIn, Ready: true}})
	box, _, _ := m.View(theme.Default(), 80, 19)
	golden.RequireEqual(t, box)
}
func TestNewSessionEnvironmentTimeoutGolden80x24(t *testing.T)  { environmentTimeoutGolden(t, 80, 24) }
func TestNewSessionEnvironmentTimeoutGolden120x40(t *testing.T) { environmentTimeoutGolden(t, 120, 40) }
func environmentTimeoutGolden(t *testing.T, cols, rows int) {
	m := New("/work/api")
	m.SetEnvironmentNoAnswer()
	box, _, _ := m.View(theme.Default(), cols, rows)
	golden.RequireEqual(t, box)
}
