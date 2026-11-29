package client

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/emmyfong/snow/internal/client/ui"
)

// lostLines are what the screen says once the connection to the server is
// gone. The last line is the hint, drawn muted.
var lostLines = []string{
	"Lost connection to the Snow server.",
	"Run snow to start it again.",
	"Press any key to close.",
}

// lostUpdate handles msg after the connection closed. Nothing reaches the
// screen, so nothing is sent on the closed connection: a key press or a
// click quits, a new size redraws the box, and the rest is dropped.
func (a *app) lostUpdate(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.KeyPressMsg, tea.MouseClickMsg:
		return tea.Quit
	case tea.WindowSizeMsg:
		a.cols, a.rows = msg.Width, msg.Height
	}
	return nil
}

// lostView draws the lost connection box in the middle of a cleared screen.
// On a narrow screen the text wraps; the box never draws past the edges.
func (a *app) lostView() tea.View {
	th := a.theme
	if a.profile != nil {
		th = th.For(a.profile.Profile)
	}
	textWidth := 0
	for _, l := range lostLines {
		textWidth = max(textWidth, ansi.StringWidth(l))
	}
	// The frame and a space on each side take 4 cells.
	width := min(textWidth+4, a.cols)
	muted := lipgloss.NewStyle().Foreground(th.Muted)
	var body []string
	for i, line := range lostLines {
		for _, l := range strings.Split(ansi.Wrap(line, max(width-4, 1), ""), "\n") {
			if i == len(lostLines)-1 {
				l = muted.Render(l)
			}
			body = append(body, " "+l)
		}
	}
	content := ui.PaneView(nil, a.cols, a.rows)
	box := ui.ChoiceBox(th, ui.ChoiceOptions{Width: width, Title: "Connection lost", Body: body, Selected: -1, Alert: true})
	if box != "" && content != "" {
		w, h := ui.Size(box)
		content = ui.Overlay(content, box, (a.cols-w)/2, max((a.rows-h)/2, 0))
	}
	v := tea.NewView(content)
	v.MouseMode = tea.MouseModeCellMotion
	return v
}
