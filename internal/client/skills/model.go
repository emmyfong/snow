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
	m.st = st
	m.takeUpdate(st)
	m.selected = min(m.selected, max(len(st.Rows)-1, 0))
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
	if m.phase == updateReview {
		m.reviewTop = max(m.reviewTop-rows, 0)
		return
	}
	m.selected = max(0, min(m.selected-rows, len(m.st.Rows)-1))
}

// Key selects a row or activates its supported control.
func (m *Model) Key(k tea.Key) api.Message {
	m.generation++
	if m.phase != updateClosed {
		return m.updateKey(k)
	}
	switch k.String() {
	case "up", "k":
		m.Scroll(1)
	case "down", "j":
		m.Scroll(-1)
	case "enter", "space":
		return m.activate()
	case "r":
		return &api.SidePaneAction{Pane: m.id, Action: "refresh"}
	}
	return nil
}

// Click selects a visible row or activates its control.
func (m *Model) Click(x, y int) api.Message {
	m.generation++
	if m.phase != updateClosed {
		return m.updateClick(x, y)
	}
	if y >= 5 && y < 5+m.listHeight() {
		i := m.first() + y - 5
		if i < len(m.st.Rows) {
			m.selected = i
		}
		return nil
	}
	if y == m.buttonY() {
		for _, sp := range ui.ButtonRowSpans(m.buttons()) {
			if x-1 >= sp.X && x-1 < sp.X+sp.W {
				if sp.Index == len(m.buttons().Choices) {
					return &api.SidePaneAction{Pane: m.id, Action: "refresh"}
				}
				return m.activate()
			}
		}
	}
	return nil
}
func (m *Model) activate() api.Message {
	if len(m.st.Rows) == 0 {
		return nil
	}
	r := m.st.Rows[m.selected]
	if r.Reason != "" {
		return nil
	}
	if r.Copy == "differs from global" {
		m.updateName = r.Name
		m.phase = updateBox
		m.choice = 0
		return nil
	}
	if r.Copy == "not copied here" {
		return &api.SidePaneAction{Pane: m.id, Action: "copy", Args: map[string]string{"name": r.Name}}
	}
	if !r.Switch {
		return nil
	}
	on := "true"
	if r.On {
		on = "false"
	}
	return &api.SidePaneAction{Pane: m.id, Action: "toggle", Args: map[string]string{"name": r.Name, "on": on}}
}
func (m *Model) listHeight() int {
	return max(m.height-10-len(ui.WrapText("Scope: "+m.st.Scope+". "+m.st.Applies, max(m.width-4, 1))), 1)
}
func (m *Model) first() int   { return max(m.selected-m.listHeight()+1, 0) }
func (m *Model) buttonY() int { return 6 + m.listHeight() }

func (m *Model) buttons() ui.ButtonRowOptions {
	o := ui.ButtonRowOptions{Width: max(m.width-2, 0), Right: "Refresh"}
	if m.width < 24 {
		o.Right = ""
		return o
	}
	if len(m.st.Rows) == 0 {
		return o
	}
	r := m.st.Rows[m.selected]
	if r.Reason != "" {
		return o
	}
	switch {
	case r.Copy == "differs from global":
		o.Choices = []string{"Update"}
	case r.Copy == "not copied here":
		o.Choices = []string{"Copy"}
	case r.Switch:
		o.Choices = []string{"Toggle"}
	}
	return o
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
