package sidebar

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/emmyfong/snow/internal/client/ui"
	"github.com/emmyfong/snow/pkg/api"
)

var choices = []string{"Files", "Git"}
var views = []string{api.PaneFiles, api.PaneGit}

func (m *Model) switchView(view string) api.Message {
	return &api.SidePaneAction{Pane: m.pane, Action: api.SidebarActView, Args: map[string]string{api.ArgSidebarView: view}}
}

func (m *Model) switchSpans() []ui.ButtonSpan {
	return ui.ButtonRowSpans(ui.ButtonRowOptions{Width: m.width, Choices: choices})
}

// View draws the switch row above the active pane.
func (m *Model) View() []string {
	if m.height <= 0 {
		return nil
	}
	var row strings.Builder
	x := 0
	for _, span := range m.switchSpans() {
		style := lipgloss.NewStyle().Foreground(m.th.Muted)
		if views[span.Index] == m.view {
			style = style.Foreground(m.th.Accent).Bold(true)
		}
		row.WriteString(strings.Repeat(" ", span.X-x))
		row.WriteString(style.Render(" " + choices[span.Index] + " "))
		x = span.X + span.W
	}
	row.WriteString(strings.Repeat(" ", m.width-x))
	return append([]string{row.String()}, m.active().View()...)
}

// Click handles a click on the switch row or the visible pane.
func (m *Model) Click(x, y int) (api.Message, string) { return m.PrepareClick(x, y)() }

// PrepareClick captures the view and Git target at mouse press.
func (m *Model) PrepareClick(x, y int) func() (api.Message, string) {
	if y == 0 {
		for _, span := range m.switchSpans() {
			if x >= span.X && x < span.X+span.W {
				return func() (api.Message, string) { return m.switchView(views[span.Index]), "" }
			}
		}
		return func() (api.Message, string) { return nil, "" }
	}
	if m.view == api.PaneGit {
		snapshot := m.git.CaptureClick(x, y-1)
		return func() (api.Message, string) {
			if m.view == api.PaneGit {
				return m.git.ClickCaptured(snapshot), ""
			}
			return nil, ""
		}
	}
	return func() (api.Message, string) {
		if m.view == api.PaneFiles {
			return m.files.Click(x, y-1), m.files.Note()
		}
		return nil, ""
	}
}
