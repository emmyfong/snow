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
	if m.phase != updateClosed {
		return m.updateOverlay(base)
	}
	return base
}
func (m *Model) listView() []string {
	if m.width < 4 || m.height < 2 {
		return nil
	}
	muted := lipgloss.NewStyle().Foreground(m.th.Muted)
	body := []string{m.folder("Global", m.st.Global), m.folder("Project", m.st.Project), m.folder("Connection", m.st.Connection), ""}
	for i := m.first(); i < m.first()+m.listHeight(); i++ {
		line := ""
		if len(m.st.Rows) == 0 && i == 0 {
			line = muted.Render(" No skills in these folders.")
		}
		if i < len(m.st.Rows) {
			r := m.st.Rows[i]
			pointer := strings.Repeat(" ", ansi.StringWidth(m.th.Glyphs.Pointer))
			if i == m.selected {
				pointer = m.th.Glyphs.Pointer
			}
			name := ansi.Truncate(ui.PlainLine(r.Name), max(min(max(m.width-27, 3), 18), 1), "")
			line = " " + pointer + " " + name + strings.Repeat(" ", max(min(max(m.width-27, 3), 18)-ansi.StringWidth(name), 0)) + "  "
			if r.Reason != "" {
				line += muted.Render(ui.PlainLine(r.Reason))
			} else {
				status := r.Copy
				color := m.th.Muted
				switch status {
				case "same as global":
					color = m.th.Success
				case "differs from global":
					color = m.th.Accent
				}
				line += lipgloss.NewStyle().Foreground(color).Render(status)
				if m.width >= 40 {
					state := r.State
					if state == "" || state == "unknown" {
						state = "unknown (unavailable)"
					}
					if r.Switch {
						state = m.th.Glyphs.Unchecked + " off"
						if r.On {
							state = m.th.Glyphs.Checked + " on"
						}
					}
					line += strings.Repeat(" ", max(22-ansi.StringWidth(status), 1)) + state
				}
			}
		}
		body = append(body, line)
	}
	body = append(body, "")
	body = append(body, ui.ButtonRow(m.th, m.buttons()))
	note := m.st.Notice
	if note == "" {
		note = "Runtime telemetry: unavailable"
	}
	if m.st.Loading {
		note = "Reading skills..."
	}
	body = append(body, muted.Render(" "+ui.PlainLine(note)))
	for _, line := range ui.WrapText("Scope: "+m.st.Scope+". "+m.st.Applies, max(m.width-4, 1)) {
		body = append(body, " "+muted.Render(line))
	}
	body = append(body, muted.Render(" r: refresh  Up/Down: select"))
	body = body[:min(len(body), max(m.height-2, 0))]
	for len(body) < m.height-2 {
		body = append(body, "")
	}
	return strings.Split(ui.Panel(m.th, ui.PanelOptions{Title: "Skills", Width: m.width, Body: strings.Join(body, "\n")}), "\n")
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
