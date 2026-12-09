package files

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/emmyfong/snow/internal/client/ui"
)

// View returns the pane's rows, each at most its width.
func (m *Model) View() []string {
	if m.width <= 0 || m.height <= 0 {
		return nil
	}
	rows := []string{m.header()}
	hint := ""
	for _, r := range m.bodyRows() {
		line := m.rowLine(r)
		if r.entry.Path == m.sel {
			action := "open"
			if r.entry.Dir {
				action = "expand"
				if m.expanded(r.entry.Path) {
					action = "collapse"
				}
			}
			hint = m.hint(action)
			if r.entry.Mark == "" && ansi.StringWidth(strings.TrimRight(ansi.Strip(line), " "))+ansi.StringWidth(hint)+2 <= m.width {
				style := lipgloss.NewStyle().Foreground(m.th.SelectionFG).Background(m.th.Selection).Bold(true)
				label := strings.TrimRight(ansi.Strip(line), " ")
				line = style.Render(label + strings.Repeat(" ", m.width-ansi.StringWidth(label)-ansi.StringWidth(hint)) + ansi.Strip(hint))
				hint = ""
			}
		}
		rows = append(rows, line)
	}
	if need := 1 + m.treeHeight() - len(rows); need > 0 {
		rows = append(rows, m.messageRows(need)...)
	}
	if m.showsOmitted() {
		rows = append(rows, m.omittedRow())
	}
	if m.errorStrip() {
		rows = append(rows, m.errorRow(ui.PlainLine(m.st.Error)))
	}
	rows = append(rows, hint)
	if len(rows) < m.height {
		rows = append(rows, make([]string, m.height-len(rows))...)
	}
	rows = rows[:m.height]
	for i, r := range rows {
		rows[i] = ansi.Truncate(r, m.width, "")
	}
	return rows
}

// header is the first row: the folder in bold, and "reading" while the
// server reads it.
func (m *Model) header() string {
	bold := lipgloss.NewStyle().Bold(true)
	muted := lipgloss.NewStyle().Foreground(m.th.Muted)
	name := ui.FolderName(m.st.Folder)
	if m.st.Folder == "" {
		name = "Files"
	}
	left := bold.Render(" " + ui.PlainLine(name))
	if m.st.Loading {
		right := muted.Render("reading ")
		if gap := m.width - ansi.StringWidth(left) - ansi.StringWidth(right); gap >= 1 {
			return left + strings.Repeat(" ", gap) + right
		}
	}
	return ansi.Truncate(left, m.width, "…")
}

// bodyRows returns the tree rows the body shows.
func (m *Model) bodyRows() []row {
	rows := m.rows()
	if len(rows) == 0 {
		return nil
	}
	h := m.treeHeight()
	first := min(max(m.top, 0), max(len(rows)-h, 0))
	last := min(first+h, len(rows))
	return rows[first:last]
}

// rowLine draws one tree row.
func (m *Model) rowLine(r row) string {
	prefix := strings.Repeat("  ", r.depth)
	if r.entry.Dir {
		if m.expanded(r.entry.Path) {
			prefix += m.th.Glyphs.Expanded + " "
		} else {
			prefix += m.th.Glyphs.Collapsed + " "
		}
	} else {
		prefix += "  "
	}
	left := ui.PlainLine(prefix + r.entry.Name)
	mark := r.entry.Mark
	markCell := 0
	if mark != "" {
		markCell = 1
	}
	leftWidth := max(m.width-markCell, 0)
	if markCell > 0 && leftWidth > 1 && ansi.StringWidth(left) > leftWidth {
		leftWidth--
	}
	left = ansi.Truncate(left, leftWidth, "…")
	pad := max(m.width-ansi.StringWidth(left)-markCell, 0)
	if r.entry.Path == m.sel {
		style := lipgloss.NewStyle().Foreground(m.th.SelectionFG).Background(m.th.Selection).Bold(true)
		return style.Render(left + strings.Repeat(" ", pad) + mark)
	}
	if mark == "" {
		return left + strings.Repeat(" ", pad)
	}
	return left + strings.Repeat(" ", pad) + m.markStyle(mark).Render(mark)
}

// markStyle colors git's one-letter mark.
func (m *Model) markStyle(mark string) lipgloss.Style {
	switch mark {
	case "A", "?":
		return lipgloss.NewStyle().Foreground(m.th.Added)
	case "D", "R", "U":
		return lipgloss.NewStyle().Foreground(m.th.Removed)
	}
	return lipgloss.NewStyle().Foreground(m.th.Accent)
}

// messageRows fills unused body rows. For an empty tree with an error, it
// returns the title, reason, and next step, cut from the end to fit.
func (m *Model) messageRows(n int) []string {
	empty := len(m.rows()) == 0
	muted := lipgloss.NewStyle().Foreground(m.th.Muted)
	var out []string
	switch {
	case !m.loaded:
		out = append(out, " "+muted.Render("Reading the folder..."))
	case empty && m.st.Error != "" && !m.st.ReadError:
		out = append(out, m.errorRow(ui.PlainLine(m.st.Error)))
	case empty && m.st.Error != "":
		out = append(out, m.errorRow("Snow cannot read this folder."))
		reason := ui.WrapText(ui.PlainLine(m.st.Error), m.width-1)
		for _, line := range reason[:min(len(reason), n-1)] {
			out = append(out, " "+muted.Render(line))
		}
		if len(out) < n {
			out = append(out, " "+muted.Render("Press r to try again."))
		}
	case empty && m.st.Omitted <= 0:
		out = append(out, " "+muted.Render("This folder has no files."))
	}
	return append(out, make([]string, n-len(out))...)
}

// omittedRow reports how many entries the tree left out.
func (m *Model) omittedRow() string {
	entry := "entries"
	if m.st.Omitted == 1 {
		entry = "entry"
	}
	muted := lipgloss.NewStyle().Foreground(m.th.Muted)
	return " " + muted.Render(fmt.Sprintf("%d more %s not shown", m.st.Omitted, entry))
}

// errorRow draws a line in the error colors.
func (m *Model) errorRow(text string) string {
	style := lipgloss.NewStyle().Foreground(m.th.ErrorFG).Background(m.th.Error)
	return style.Render(ansi.Truncate(" "+text, m.width, "…"))
}

// hint names the action that Enter performs on the selected row.
func (m *Model) hint(action string) string {
	if len(" Enter to ")+len(action) <= m.width {
		action = "to " + action
	}
	return " " + ui.KeyHints(m.th, []ui.Hint{
		{Key: "Enter", Desc: action},
	}, max(m.width-1, 0))
}

// Cursor says where the terminal's cursor goes; the files pane has none.
func (m *Model) Cursor() (x, y int, ok bool) { return 0, 0, false }
