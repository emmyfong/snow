// Package skills draws the skills pane from the server's folder comparison.
package skills

import (
	tea "charm.land/bubbletea/v2"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/internal/client/ui"
	"github.com/emmyfong/snow/pkg/api"
)

// Model is the client half of a skills pane.
type Model struct {
	id                int
	th                theme.Theme
	width, height     int
	st                api.SkillsState
	selected          int
	action            int
	noticeOpen        bool
	noticeTop         int
	updateName        string
	phase             updatePhase
	choice, reviewTop int
	generation        uint64
}

// New returns a skills pane for id.
func New(id int, th theme.Theme) *Model { return &Model{id: id, th: th} }

// SetSize sets the available cell dimensions.
func (m *Model) SetSize(w, h int) { m.generation++; m.width, m.height = w, h }

// SetTheme changes the pane's colors.
func (m *Model) SetTheme(th theme.Theme) { m.th = th }

// SetState takes a server snapshot.
func (m *Model) SetState(st api.SkillsState) {
	m.generation++
	if st.Notice != m.st.Notice {
		m.noticeTop = 0
	}
	if st.Notice == "" {
		m.noticeOpen = false
	}
	m.st = st
	m.takeUpdate(st)
	m.selected = min(m.selected, max(len(st.Rows)-1, 0))
	m.action = min(m.action, max(len(m.actions())-1, 0))
}

// Cursor reports that the pane has no text cursor.
func (*Model) Cursor() (int, int, bool) { return 0, 0, false }

// Paste accepts no text.
func (*Model) Paste(string) {}

// Animating reports that the pane needs no animation ticks.
func (*Model) Animating() bool { return false }

// Tick advances no animation.
func (*Model) Tick() {}

// Scroll selects the next visible skill.
func (m *Model) Scroll(rows int) {
	m.generation++
	if m.noticeOpen {
		m.scrollNotice(-rows)
		return
	}
	if m.phase == updateReview {
		m.reviewTop = max(m.reviewTop-rows, 0)
		return
	}
	m.selected = max(0, min(m.selected-rows, len(m.st.Rows)-1))
	m.action = 0
}

// Key selects a row or activates its supported control.
func (m *Model) Key(k tea.Key) api.Message {
	m.generation++
	if m.noticeOpen {
		m.noticeKey(k)
		return nil
	}
	if m.phase != updateClosed {
		return m.updateKey(k)
	}
	switch k.String() {
	case "up", "k":
		m.Scroll(1)
	case "down", "j":
		m.Scroll(-1)
	case "left":
		m.moveAction(-1)
	case "right", "tab":
		m.moveAction(1)
	case "enter", "space":
		return m.activate()
	case "r":
		return &api.SidePaneAction{Pane: m.id, Action: "refresh"}
	case "n":
		m.openNotice()
	}
	return nil
}

// Click selects a visible row or activates its control.
func (m *Model) Click(x, y int) api.Message {
	m.generation++
	if m.noticeOpen {
		m.noticeClick(x, y)
		return nil
	}
	if m.phase != updateClosed {
		return m.updateClick(x, y)
	}
	if y >= 5 && y < 5+m.listHeight() {
		row := (y - 5) / m.rowLayout().height
		i := m.first() + row
		if row < max(m.listHeight()/m.rowLayout().height, 1) && i < len(m.st.Rows) {
			if m.selected != i {
				m.action = 0
			}
			m.selected = i
		}
		return nil
	}
	for row, buttons := range m.buttonRows() {
		if y != m.buttonY()+row {
			continue
		}
		for _, sp := range ui.ButtonRowSpans(buttons) {
			if x-1 >= sp.X && x-1 < sp.X+sp.W {
				if sp.Index == len(buttons.Choices) {
					return &api.SidePaneAction{Pane: m.id, Action: "refresh"}
				}
				m.action = sp.Index
				return m.activate()
			}
		}
	}
	if y >= m.noticeY() && y < m.noticeY()+len(m.noticePreview()) {
		m.openNotice()
	}
	return nil
}
func (m *Model) actions() []string {
	if len(m.st.Rows) == 0 {
		return nil
	}
	r := m.st.Rows[m.selected]
	if r.Reason != "" {
		return nil
	}
	var actions []string
	switch r.Copy {
	case "differs from global":
		actions = append(actions, "Update")
	case "not copied here":
		actions = append(actions, "Copy")
	}
	if r.Switch {
		actions = append(actions, "Toggle")
	}
	return actions
}

func (m *Model) moveAction(delta int) {
	if count := len(m.actions()); count > 0 {
		m.action = (m.action + delta + count) % count
	}
}

func (m *Model) activate() api.Message {
	actions := m.actions()
	if len(actions) == 0 {
		return nil
	}
	r := m.st.Rows[m.selected]
	switch actions[m.action] {
	case "Update":
		m.updateName = r.Name
		m.phase = updateBox
		m.choice = 0
		return nil
	case "Copy":
		return &api.SidePaneAction{Pane: m.id, Action: "copy", Args: map[string]string{"name": r.Name}}
	}
	on := "true"
	if r.On {
		on = "false"
	}
	return &api.SidePaneAction{Pane: m.id, Action: "toggle", Args: map[string]string{"name": r.Name, "on": on}}
}
func (m *Model) listHeight() int {
	return max(m.height-8-len(m.buttonRows())-len(m.noticePreview())-len(ui.WrapText("Scope: "+m.st.Scope+". "+m.st.Applies, max(m.width-4, 1))), m.rowLayout().height)
}
func (m *Model) first() int {
	return max(m.selected-max(m.listHeight()/m.rowLayout().height, 1)+1, 0)
}
func (m *Model) buttonY() int { return 6 + m.listHeight() }

func (m *Model) buttons() ui.ButtonRowOptions {
	o := ui.ButtonRowOptions{Width: max(m.width-2, 0), Right: "Refresh"}
	if m.width < 24 {
		o.Right = ""
		return o
	}
	o.Choices = m.actions()
	if len(o.Choices) > 1 {
		o.Choices[m.action] = m.th.Glyphs.Pointer + o.Choices[m.action]
		if len(ui.ButtonRowSpans(o)) < len(o.Choices)+1 {
			o.Right = ""
		}
	}
	return o
}

func (m *Model) buttonRows() []ui.ButtonRowOptions {
	o := m.buttons()
	rows := []ui.ButtonRowOptions{o}
	if m.width >= 24 && o.Right == "" {
		rows = append(rows, ui.ButtonRowOptions{Width: o.Width, Right: "Refresh"})
	}
	return rows
}

// PrepareClick captures a press. A state or input change cancels its release,
// so a new review cannot turn an earlier press into replacement approval.
func (m *Model) PrepareClick(x, y int) func() api.Message {
	generation := m.generation
	return func() api.Message {
		if m.generation != generation {
			return nil
		}
		return m.Click(x, y)
	}
}
