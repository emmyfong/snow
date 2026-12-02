package skills

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/emmyfong/snow/internal/client/ui"
	"github.com/emmyfong/snow/internal/textdiff"
	"github.com/emmyfong/snow/pkg/api"
)

type updatePhase int

const (
	updateClosed updatePhase = iota
	updateBox
	updateWaiting
	updateReview
	updateReplacing
)

func (m *Model) updateKey(k tea.Key) api.Message {
	if k.Code == tea.KeyEscape {
		switch m.phase {
		case updateReview:
			m.phase = updateBox
			m.choice = 0
		case updateReplacing:
			return nil
		default:
			m.closeUpdate()
		}
		return nil
	}
	if m.phase == updateWaiting || m.phase == updateReplacing {
		return nil
	}
	count := 3
	if m.phase == updateReview {
		count = 2
	}
	switch k.String() {
	case "left", "up":
		m.choice = (m.choice + count - 1) % count
	case "right", "down", "tab":
		m.choice = (m.choice + 1) % count
	case "pgdown":
		m.reviewTop += max(m.height/2, 1)
	case "pgup":
		m.reviewTop = max(m.reviewTop-max(m.height/2, 1), 0)
	case "enter", "space":
		return m.updateChoose()
	}
	return nil
}
func (m *Model) updateChoose() api.Message {
	action := ""
	switch m.phase {
	case updateBox:
		if m.choice == 1 {
			action = "review"
			m.phase = updateWaiting
		} else {
			m.closeUpdate()
		}
	case updateReview:
		if m.choice == 0 {
			if !m.replaceVisible() {
				return nil
			}
			action = "replace"
			m.phase = updateReplacing
		} else {
			m.closeUpdate()
		}
	}
	if action == "" {
		return nil
	}
	m.choice = 0
	return &api.SidePaneAction{Pane: m.id, Action: action, Args: map[string]string{"name": m.updateName}}
}
func (m *Model) closeUpdate() {
	m.updateName = ""
	m.phase = updateClosed
	m.choice = 0
	m.reviewTop = 0
}
func (m *Model) takeUpdate(st api.SkillsState) {
	if st.Loading {
		return
	}
	switch m.phase {
	case updateWaiting:
		if st.ReviewName == m.updateName {
			m.phase = updateReview
			m.choice = 1
			m.reviewTop = 0
		} else {
			m.phase = updateBox
		}
	case updateReplacing:
		m.closeUpdate()
	}
}
func (m *Model) updateOptions() ui.ChoiceOptions {
	width := max(min(m.width, 76), 4)
	o := ui.ChoiceOptions{Width: width, Title: fmt.Sprintf("Update %q from global", ui.PlainLine(m.updateName)), Selected: m.choice}
	switch m.phase {
	case updateBox:
		o.Body = ui.WrapText("This copy and the global skill differ.", max(width-4, 1))
		if m.st.Notice != "" {
			o.Body = append(o.Body, ui.WrapText(ui.PlainLine(m.st.Notice), max(width-4, 1))...)
		}
		o.Body = append(o.Body, "", ui.KeyHints(m.th, []ui.Hint{{Key: "Left/Right", Desc: "choose"}, {Key: "Enter", Desc: "select"}, {Key: "Esc", Desc: "close"}}, width-2))
		o.Choices = []string{"Keep mine", "Review changes", "Cancel"}
	case updateWaiting:
		o.Body = []string{"Reading changes..."}
	case updateReplacing:
		o.Body = []string{"Replacing this copy and keeping its backup..."}
	case updateReview:
		o.Title = ui.PlainLine(m.updateName) + ": changes from global"
		lines := m.reviewLines(width - 4)
		room := max(m.height-11, 1)
		top := min(m.reviewTop, max(len(lines)-room, 0))
		o.Body = []string{"- this copy    + global skill", ""}
		o.Body = append(o.Body, lines[top:min(top+room, len(lines))]...)
		if len(lines) > room {
			o.Body = append(o.Body, "PgUp/PgDown or wheel: more files")
		}
		o.Body = append(o.Body, ui.KeyHints(m.th, []ui.Hint{{Key: "Left/Right", Desc: "choose"}, {Key: "Enter", Desc: "select"}, {Key: "Esc", Desc: "back"}}, width-2))
		o.Choices = []string{"Replace with global", "Keep mine"}
	}
	for i := range o.Body {
		o.Body[i] = " " + o.Body[i]
	}
	return o
}
func (m *Model) reviewLines(width int) []string {
	var out []string
	for _, file := range m.st.Review {
		out = append(out, ui.PlainLine(file.Path))
		if file.Kind == "binary" {
			out = append(out, "binary file differs", "")
			continue
		}
		diff := textdiff.Lines(file.Before, file.After)
		if added, removed := textdiff.Counts(diff); added == 0 && removed == 0 && file.Before != file.After {
			out = append(out, "Line endings differ.")
		}
		lines := make([]ui.DiffLine, 0, len(diff))
		for _, line := range diff {
			lines = append(lines, ui.DiffLine{Op: ui.DiffOp(line.Op), Text: line.Text})
		}
		view := ui.DiffView(m.th, ui.DiffOptions{Width: width, Lines: lines, Context: 3, MaxRows: max(m.height-11, 3)})
		if view != "" {
			out = append(out, strings.Split(view, "\n")...)
		}
		out = append(out, "")
	}
	return out
}
func (m *Model) updateOverlay(base []string) []string {
	box := ui.ChoiceBox(m.th, m.updateOptions())
	w, h := ui.Size(box)
	x, y := max((m.width-w)/2, 0), max((m.height-h)/2, 0)
	return strings.Split(ui.Overlay(strings.Join(base, "\n"), box, x, y), "\n")
}
func (m *Model) updateClick(x, y int) api.Message {
	opts := m.updateOptions()
	w, h := ui.Size(ui.ChoiceBox(m.th, opts))
	x -= max((m.width-w)/2, 0)
	y -= max((m.height-h)/2, 0)
	for _, sp := range ui.ChoiceButtons(opts) {
		if y == sp.Y && x >= sp.X && x < sp.X+sp.W {
			m.choice = sp.Index
			return m.updateChoose()
		}
	}
	return nil
}

func (m *Model) replaceVisible() bool {
	if m.width < 24 {
		return false
	}
	o := m.updateOptions()
	_, height := ui.Size(ui.ChoiceBox(m.th, o))
	if o.Width > m.width || height > m.height {
		return false
	}
	for _, sp := range ui.ChoiceButtons(o) {
		if sp.Index == 0 {
			return sp.W >= len("Replace with global")+2 && sp.Y < m.height-1
		}
	}
	return false
}
