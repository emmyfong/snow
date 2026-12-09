package gitpane

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/emmyfong/snow/internal/client/theme"
)

// changeWord maps either side of a change to its status colors. A conflict
// overrides both sides, including conflicts git marks with another code.
func changeWord(th theme.Theme, e entry) (word string, fg, bg color.Color) {
	code := changeCode(e)
	if code == "U" {
		return "conflict", th.ErrorFG, th.Error
	}
	switch code {
	case "A":
		return "added", th.Added, nil
	case "M", "T":
		return "modified", th.Modified, nil
	case "D":
		return "deleted", th.Removed, nil
	case "R":
		return "renamed", th.Accent, nil
	case "C":
		return "copied", th.Accent, nil
	case "?":
		return "untracked", th.Muted, nil
	default:
		return "changed", th.Muted, nil
	}
}

func changeCode(e entry) string {
	if e.change.Conflict {
		return "U"
	}
	if e.staged {
		return e.change.Index
	}
	return e.change.Work
}

// changeCell reserves the status column and keeps the tail of the path visible.
func (m *Model) changeCell(e entry, width int) string {
	wordWidth := 10
	word, fg, bg := changeWord(m.th, e)
	if width < 2*wordWidth {
		// The sidebar can be only 15 columns in an 80-column window.
		// The porcelain mark leaves room to identify the file.
		wordWidth = 2
		word = ansi.Truncate(changeCode(e), 1, "")
	}
	style := lipgloss.NewStyle().Foreground(fg)
	selected := m.mode != modeCommit && m.selKey == e.key()
	if selected && bg == nil {
		// Status foregrounds target the normal background. Selection has
		// its own contrast pair; conflicts retain their error chip.
		style = style.Foreground(m.th.SelectionFG)
		bg = m.th.Selection
	}
	if bg != nil {
		style = style.Background(bg)
	}
	rest := strings.Repeat(" ", wordWidth-len(word)) + cutLeft(pathText(e.change), max(width-wordWidth, 0))
	if selected {
		rest += strings.Repeat(" ", max(width-len(word)-ansi.StringWidth(rest), 0))
		rest = lipgloss.NewStyle().Foreground(m.th.SelectionFG).Background(m.th.Selection).Render(rest)
	}
	return style.Render(word) + rest
}
