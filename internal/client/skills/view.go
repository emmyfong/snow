package skills

import (
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/emmyfong/snow/internal/client/ui"
	"strings"
)

// View draws the pane within its dimensions.
func (m *Model) View() []string {
	base := m.listView()
	if m.noticeOpen {
		return m.overlay(base, ui.ChoiceBox(m.th, m.noticeOptions()))
	}
	if m.phase != updateClosed {
		return m.overlay(base, ui.ChoiceBox(m.th, m.updateOptions()))
	}
	return base
}
func (m *Model) listView() []string {
	if m.width < 4 || m.height < 2 {
		return nil
	}
	muted := lipgloss.NewStyle().Foreground(m.th.Muted)
	body := []string{m.folder("Global", m.st.Global), m.folder("Project", m.st.Project), m.folder("Connection", m.st.Connection), ""}
	var list []string
	if len(m.st.Rows) == 0 {
		list = append(list, muted.Render(" No skills in these folders."))
	}
	for i := m.first(); i < len(m.st.Rows) && len(list)+m.rowLayout().height <= m.listHeight(); i++ {
		list = append(list, m.rowLines(m.st.Rows[i], i == m.selected)...)
	}
	list = list[:min(len(list), m.listHeight())]
	for len(list) < m.listHeight() {
		list = append(list, "")
	}
	body = append(body, list...)
	body = append(body, "")
	for _, buttons := range m.buttonRows() {
		body = append(body, ui.ButtonRow(m.th, buttons))
	}
	body = append(body, m.noticePreview()...)
	for _, line := range ui.WrapText("Scope: "+m.st.Scope+". "+m.st.Applies, max(m.width-4, 1)) {
		body = append(body, " "+muted.Render(line))
	}
	body = append(body, m.keyHints())
	body = body[:min(len(body), max(m.height-2, 0))]
	for len(body) < m.height-2 {
		body = append(body, "")
	}
	return strings.Split(ui.Panel(m.th, ui.PanelOptions{Title: "Skills", Width: m.width, Body: strings.Join(body, "\n")}), "\n")
}

func (m *Model) keyHints() string {
	actions := len(m.actions())
	if m.width >= 28 && actions < 2 {
		return lipgloss.NewStyle().Foreground(m.th.Muted).Render(" r: refresh  Up/Down: select")
	}
	hints := []ui.Hint{{Key: "Up/Down", Desc: "select"}, {Key: "r", Desc: "refresh"}}
	if actions > 0 {
		hints = append([]ui.Hint{{Key: "Enter", Desc: "select"}}, hints...)
	}
	if actions > 1 {
		hints = append([]ui.Hint{{Key: "Tab", Desc: "action"}}, hints...)
	}
	return " " + ui.KeyHints(m.th, hints, max(m.width-3, 1))
}

func (m *Model) overlay(base []string, box string) []string {
	w, h := ui.Size(box)
	x, y := max((m.width-w)/2, 0), max((m.height-h)/2, 0)
	return strings.Split(ui.Overlay(strings.Join(base, "\n"), box, x, y), "\n")
}

func (m *Model) folder(label, value string) string {
	prefix := " " + label + strings.Repeat(" ", max(12-ansi.StringWidth(label), 1))
	value = ui.PlainLine(value)
	available := max(m.width-2-ansi.StringWidth(prefix), 0)
	if ansi.StringWidth(value) > available {
		value = ansi.TruncateLeft(value, ansi.StringWidth(value)-available+3, "...")
	}
	return prefix + value
}
