package sidebar

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/emmyfong/snow/internal/client/ui"
	"github.com/emmyfong/snow/pkg/api"
)

var choices = []string{"Files", "Git"}
var views = []string{api.PaneFiles, api.PaneGit}

func (m *Model) switchView(view string) api.Message {
	return &api.SidePaneAction{Pane: m.pane, Action: api.SidebarActView, Args: map[string]string{api.ArgSidebarView: view}}
}

func (m *Model) switchSpans() []ui.ButtonSpan {
	spans := ui.ButtonRowSpans(ui.ButtonRowOptions{Width: m.width, Choices: choices})
	if len(spans) == len(choices) || m.width < 2 {
		return spans
	}
	// Drop the padding before shortening the labels, so both views stay
	// clickable in a narrow pane.
	filesWidth, gitWidth := ansi.StringWidth(choices[0]), ansi.StringWidth(choices[1])
	if m.width >= filesWidth+1+gitWidth {
		return []ui.ButtonSpan{
			{Index: 0, W: filesWidth},
			{Index: 1, X: filesWidth + 1, W: gitWidth},
		}
	}
	return []ui.ButtonSpan{{Index: 0, W: 1}, {Index: 1, X: min(2, m.width-1), W: 1}}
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
		label := choices[span.Index]
		if span.W == ansi.StringWidth(label)+2 {
			label = " " + label + " "
		}
		row.WriteString(style.Render(ansi.Truncate(label, span.W, "")))
		x = span.X + span.W
	}
	row.WriteString(strings.Repeat(" ", m.width-x))
	rows := []string{row.String()}
	if m.controls() != 0 {
		rows = append(rows, lipgloss.NewStyle().Foreground(m.th.Accent).Render(ansi.Truncate(m.controlText(), m.width, "")))
	}
	return append(rows, m.active().View()...)
}

func (m *Model) controlText() string {
	text := "Terminal Chat"
	if m.width < 14 {
		text = "Term Chat"
	}
	if m.width < 10 {
		text = "T C"
	}
	if m.waiting {
		text += "!"
	}
	return text
}

// Click handles a click on the switch row or the visible pane.
func (m *Model) Click(x, y int) (api.Message, string) { return m.PrepareClick(x, y)() }

// PrepareClick captures the view and Git target at mouse press.
func (m *Model) PrepareClick(x, y int) func() (api.Message, string) {
	if m.controls() != 0 && y == 1 {
		target := 0
		text := m.controlText()
		gap := strings.IndexByte(text, ' ')
		if x >= 0 && x < gap {
			target = m.terminal
		} else if x > gap && x < len(text) && x < m.width {
			target = m.chat
		}
		return func() (api.Message, string) {
			if target == 0 {
				return nil, ""
			}
			return &api.Command{Op: api.OpToggleIDE, Target: target}, ""
		}
	}
	if y == 0 {
		for _, span := range m.switchSpans() {
			if x >= span.X && x < span.X+span.W {
				return func() (api.Message, string) { return m.switchView(views[span.Index]), "" }
			}
		}
		return func() (api.Message, string) { return nil, "" }
	}
	if m.view == api.PaneGit {
		snapshot := m.git.CaptureClick(x, y-1-m.controls())
		return func() (api.Message, string) {
			if m.view == api.PaneGit {
				return m.git.ClickCaptured(snapshot), ""
			}
			return nil, ""
		}
	}
	return func() (api.Message, string) {
		if m.view == api.PaneFiles {
			return m.files.Click(x, y-1-m.controls()), m.files.Note()
		}
		return nil, ""
	}
}
