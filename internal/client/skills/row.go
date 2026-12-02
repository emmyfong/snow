package skills

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/emmyfong/snow/internal/client/ui"
	"github.com/emmyfong/snow/pkg/api"
)

type skillRowLayout struct {
	nameWidth               int
	height                  int
	statusBelow, stateBelow bool
}

func (m *Model) rowLayout() skillRowLayout {
	inner := max(m.width-2, 1)
	prefix := ansi.StringWidth(m.th.Glyphs.Pointer) + 2
	// Reserve the complete copy status and unavailable runtime state before
	// assigning space to the name. Smaller panes put the details below it.
	l := skillRowLayout{nameWidth: min(18, inner-prefix-2-22-21), height: 1}
	if m.width >= 40 && l.nameWidth >= 3 {
		return l
	}
	l.nameWidth = min(18, inner-prefix-2-ansi.StringWidth("differs from global"))
	if l.nameWidth >= 3 {
		l.stateBelow = m.width >= 40
		if l.stateBelow {
			l.height++
		}
		return l
	}
	l.nameWidth = max(inner-prefix, 1)
	l.statusBelow = true
	l.height += len(ui.WrapText("differs from global", max(inner-1, 1)))
	return l
}

func (m *Model) rowLines(r api.SkillRow, selected bool) []string {
	l := m.rowLayout()
	pointer := strings.Repeat(" ", ansi.StringWidth(m.th.Glyphs.Pointer))
	if selected {
		pointer = m.th.Glyphs.Pointer
	}
	name := ansi.Truncate(ui.PlainLine(r.Name), l.nameWidth, "")
	prefix := " " + pointer + " " + name + strings.Repeat(" ", max(l.nameWidth-ansi.StringWidth(name), 0)) + "  "
	text, color := r.Copy, m.th.Muted
	switch text {
	case "same as global":
		color = m.th.Success
	case "differs from global":
		color = m.th.Accent
	}
	if r.Reason != "" {
		text, color = ui.PlainLine(r.Reason), m.th.Muted
	}
	style := lipgloss.NewStyle().Foreground(color)
	var lines []string
	if l.statusBelow {
		lines = append(lines, strings.TrimRight(prefix, " "))
		for _, line := range ui.WrapText(text, max(m.width-3, 1)) {
			lines = append(lines, " "+style.Render(line))
		}
	} else {
		line := prefix + style.Render(text)
		if m.width >= 40 && r.Reason == "" && !l.stateBelow {
			line += strings.Repeat(" ", max(22-ansi.StringWidth(text), 1)) + m.runtimeState(r)
		}
		lines = append(lines, line)
		if l.stateBelow && r.Reason == "" {
			lines = append(lines, " "+m.runtimeState(r))
		}
	}
	for len(lines) < l.height {
		lines = append(lines, "")
	}
	return lines[:l.height]
}

func (m *Model) runtimeState(r api.SkillRow) string {
	if r.Switch {
		if r.On {
			return m.th.Glyphs.Checked + " on"
		}
		return m.th.Glyphs.Unchecked + " off"
	}
	if r.State == "" || r.State == "unknown" {
		return "unknown (unavailable)"
	}
	return ui.PlainLine(r.State)
}
