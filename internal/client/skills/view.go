package skills

import (
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/emmyfong/snow/internal/client/ui"
	"strings"
)

// View draws the pane within its dimensions.
func (m *Model) View() []string {
	if m.width < 4 || m.height < 2 {
		return nil
	}
	muted := lipgloss.NewStyle().Foreground(m.th.Muted)
	body := []string{" Global      " + ui.PlainLine(m.st.Global), " Project     " + ui.PlainLine(m.st.Project), " Connection  " + ui.PlainLine(m.st.Connection), ""}
	for i := m.first(); i < m.first()+m.listHeight(); i++ {
		line := ""
		if len(m.st.Rows) == 0 && i == 0 {
			line = muted.Render(" No skills in these folders.")
		}
		if i < len(m.st.Rows) {
			r := m.st.Rows[i]
			pointer := " "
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
	button := ""
	if len(m.st.Rows) > 0 && m.st.Rows[m.selected].Switch && m.st.Rows[m.selected].Reason == "" && m.width >= 24 {
		button = " Toggle  Enter"
	}
	body = append(body, button)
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
