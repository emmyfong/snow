package newsession

import (
	"github.com/charmbracelet/x/ansi"
	"github.com/emmyfong/snow/internal/client/runtimepick"
	"github.com/emmyfong/snow/internal/client/ui"
	"github.com/emmyfong/snow/pkg/api"
)

// SetRuntimes replaces the checked connections for this environment.
func (m *Model) SetRuntimes(list []api.RuntimeConnection) {
	m.runtimes = append([]api.RuntimeConnection(nil), list...)
	m.runtimesKnown = true
	m.fitStart()
}

// ResetRuntimes clears the previous environment's connections while a new
// list is pending.
func (m *Model) ResetRuntimes() {
	m.runtimes = nil
	m.runtimesKnown = false
	m.start = 0
}

// SetSize records the area available to the dialog.
func (m *Model) SetSize(cols, rows int) {
	m.cols, m.rows = cols, rows
	m.fitStart()
}

func (m *Model) fitStart() {
	if m.start >= len(m.startItems()) {
		m.start = 0
	}
}
func (m *Model) readyRuntime() bool {
	for _, connection := range m.runtimes {
		if runtimepick.Ready(connection) {
			return true
		}
	}
	return false
}
func (m *Model) extraStartFits() bool {
	// Include the layout spacer, footer, and both panel edges.
	needed := layoutFirstRow + len(layoutRows) + 4 + m.environmentRows() + 1
	return m.rows == 0 || needed <= m.rows
}
func (m *Model) startItems() []ui.ListItem {
	items := []ui.ListItem{{Cols: []string{startLabel("Shell", m.environment().Distro), "terminal for commands"}}}
	if m.readyRuntime() && m.extraStartFits() {
		items = append(items, ui.ListItem{Cols: []string{startLabel("Claude Code", m.environment().Distro)}})
	}
	return items
}
func (m *Model) signInLine() string {
	if !m.runtimesKnown || m.readyRuntime() || !m.extraStartFits() {
		return ""
	}
	line := startLabel("Claude Code", m.environment().Distro)
	signedOut := true
	for _, connection := range m.runtimes {
		if connection.Status != api.RuntimeStatusSignedOut {
			signedOut = false
			break
		}
	}
	if signedOut {
		line += " is not signed in. Use /login in a chat."
	} else {
		line += " is not ready. Open /login in a chat to see why."
	}
	line = signInIndent + line
	if m.cols > 0 && ansi.StringWidth(line) > min(maxDialogWidth, m.cols-4)-2 {
		return ""
	}
	return line
}

// signInIndent sets the sign-in line under the row text, as the list rows do.
const signInIndent = "  "

func (m *Model) startRows() int {
	count := len(m.startItems())
	if m.signInLine() != "" {
		count++
	}
	return count
}
