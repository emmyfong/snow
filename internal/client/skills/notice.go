package skills

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/emmyfong/snow/internal/client/ui"
)

func (m *Model) noticeY() int { return m.buttonY() + len(m.buttonRows()) }

func (m *Model) noticeTitle() string {
	if m.st.NoticeTitle == "" {
		return "Notice"
	}
	return m.st.NoticeTitle
}

func (m *Model) noticePreview() []string {
	muted := lipgloss.NewStyle().Foreground(m.th.Muted)
	if m.st.Loading {
		return []string{muted.Render(" Reading skills...")}
	}
	if m.st.Notice == "" {
		var lines []string
		for _, line := range ui.WrapText("Runtime telemetry: unavailable", max(m.width-4, 1)) {
			lines = append(lines, muted.Render(" "+line))
		}
		return lines
	}
	lines := []string{muted.Render(" " + m.noticeTitle())}
	text := ui.WrapText(ui.PlainLine(m.st.Notice), max(m.width-4, 1))
	for _, line := range text[:min(len(text), 2)] {
		lines = append(lines, muted.Render(" "+line))
	}
	return append(lines, " "+ui.KeyHints(m.th, []ui.Hint{{Key: "n", Desc: "notice details"}}, max(m.width-3, 1)))
}

func (m *Model) openNotice() {
	if m.st.Notice != "" && !m.st.Loading {
		m.noticeOpen = true
		m.noticeTop = 0
	}
}

func (m *Model) noticeText() []string {
	return ui.WrapText(ui.PlainLine(m.st.Notice), max(min(m.width, 76)-4, 1))
}

func (m *Model) noticeRoom() int { return max(m.height-9, 1) }

func (m *Model) scrollNotice(rows int) {
	m.noticeTop = max(0, min(m.noticeTop+rows, max(len(m.noticeText())-m.noticeRoom(), 0)))
}

func (m *Model) noticeOptions() ui.ChoiceOptions {
	lines := m.noticeText()
	top := min(m.noticeTop, max(len(lines)-m.noticeRoom(), 0))
	o := ui.ChoiceOptions{Width: max(min(m.width, 76), 4), Title: m.noticeTitle(), Choices: []string{"Close"}}
	for _, line := range lines[top:min(top+m.noticeRoom(), len(lines))] {
		o.Body = append(o.Body, " "+line)
	}
	o.Body = append(o.Body, "", " "+ui.KeyHints(m.th, []ui.Hint{{Key: "Up/Down", Desc: "scroll"}, {Key: "Esc", Desc: "close"}}, max(o.Width-3, 1)))
	return o
}

func (m *Model) noticeKey(k tea.Key) {
	switch k.String() {
	case "esc", "enter", "space":
		m.noticeOpen = false
	case "up", "k":
		m.scrollNotice(-1)
	case "down", "j":
		m.scrollNotice(1)
	case "pgup":
		m.scrollNotice(-m.noticeRoom())
	case "pgdown":
		m.scrollNotice(m.noticeRoom())
	}
}

func (m *Model) noticeClick(x, y int) {
	o := m.noticeOptions()
	w, h := ui.Size(ui.ChoiceBox(m.th, o))
	x -= max((m.width-w)/2, 0)
	y -= max((m.height-h)/2, 0)
	for _, sp := range ui.ChoiceButtons(o) {
		if y == sp.Y && x >= sp.X && x < sp.X+sp.W {
			m.noticeOpen = false
			return
		}
	}
}
