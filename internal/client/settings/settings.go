// Package settings is the settings screen and its group interface.
package settings

import (
	"image/color"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"github.com/emmyfong/snow/internal/client/keys"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/internal/client/ui"
)

// Group is one section of the settings screen. Feature packages implement it
// without importing this package.
type Group interface {
	// Title is the name shown in the group list.
	Title() string
	// Update handles keys and clicks while the group has focus.
	// Tab never reaches Update; it returns focus to the list.
	// Modified Tab combinations follow normal key routing.
	Update(msg tea.Msg) tea.Cmd
	// Leave runs when focus returns to the group list.
	Leave() tea.Cmd
	// View draws the group beside the group list without changing group state.
	View(th theme.Theme, width, height int) string
}

type sizedGroup interface {
	SetSize(width, height int)
}

type committedThemeGroup interface {
	SetCommittedTheme(theme.Theme)
}

// CloseMsg asks the app to close the settings screen.
type CloseMsg struct{}

// Model is the settings screen.
type Model struct {
	groups            []Group
	notice            string
	selected          int
	active            bool
	cols, rows        int
	theme             theme.Theme
	base              theme.Theme
	profile           *colorprofile.Profile
	paintedBackground color.Color
}

// New returns the settings screen with groups in the order given.
func New(groups []Group) *Model {
	th := theme.Default()
	return &Model{groups: append([]Group(nil), groups...), theme: th, base: th}
}

// AddGroups appends groups after the existing screen state has been created.
func (m *Model) AddGroups(groups []Group) {
	m.groups = append(m.groups, groups...)
	m.sizeGroups()
}

// SetNotice shows a config read failure while the screen uses defaults.
func (m *Model) SetNotice(notice string) {
	m.notice = notice
	m.sizeGroups()
}

// SetSize sets the screen size in cells.
func (m *Model) SetSize(cols, rows int) {
	m.cols, m.rows = cols, rows
	m.sizeGroups()
}

func (m *Model) groupSize() (int, int) {
	w := min(72, m.cols-4)
	if w < 4 {
		return 0, 0
	}
	extraRows := 1
	if m.notice != "" {
		extraRows++
	}
	listRows := max(m.rows-4, extraRows+1) - extraRows
	inner := w - 2
	return max(inner-groupListWidth(w)-3, 1), listRows
}

func groupListWidth(boxWidth int) int {
	return min(22, max((boxWidth-2)/3, 12))
}

func (m *Model) sizeGroups() {
	width, height := m.groupSize()
	for _, group := range m.groups {
		if sized, ok := group.(sizedGroup); ok {
			sized.SetSize(width, height)
		}
	}
}

// SetTheme changes the theme used to draw the screen.
func (m *Model) SetTheme(th theme.Theme) {
	m.base = th
	m.adaptTheme()
}

// SetPreviewTheme changes the drawing theme without changing the restore point.
func (m *Model) SetPreviewTheme(th theme.Theme) {
	m.theme = th
	if m.profile != nil {
		m.theme = m.theme.ForBackground(*m.profile, m.paintedBackground)
	}
}

// SetCommittedTheme updates group restore points after an external config change.
func (m *Model) SetCommittedTheme(th theme.Theme) {
	for _, group := range m.groups {
		if themed, ok := group.(committedThemeGroup); ok {
			themed.SetCommittedTheme(th)
		}
	}
}

// CurrentTheme returns the raw theme shown by the active group, or the screen.
func (m *Model) CurrentTheme() theme.Theme {
	if m.active {
		if group, ok := m.groups[m.selected].(interface {
			ThemePreview() (theme.Theme, bool)
		}); ok {
			if th, previewing := group.ThemePreview(); previewing {
				return th
			}
		}
	}
	return m.base
}

// SetPaintedBackground adapts secondary text to the background Snow applies.
func (m *Model) SetPaintedBackground(bg color.Color) {
	m.paintedBackground = bg
	m.adaptTheme()
}

func (m *Model) adaptTheme() {
	m.theme = m.CurrentTheme()
	if m.profile != nil {
		m.theme = m.theme.ForBackground(*m.profile, m.paintedBackground)
	}
}

// Update handles settings navigation and sends focused input to its group.
func (m *Model) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.ColorProfileMsg:
		m.profile = &msg.Profile
		m.adaptTheme()
	case tea.KeyPressMsg:
		tab := msg.Code == tea.KeyTab && keys.WithoutLocks(msg.Mod) == 0
		if m.active {
			if tab {
				return m.leaveGroup()
			}
			cmd := m.groups[m.selected].Update(msg)
			if msg.Code == tea.KeyEscape {
				return tea.Sequence(cmd, m.leaveGroup())
			}
			return cmd
		}
		switch {
		case msg.Code == tea.KeyEscape:
			return closeSettings
		case msg.Code == tea.KeyUp:
			m.selected = max(m.selected-1, 0)
		case msg.Code == tea.KeyDown:
			m.selected = min(m.selected+1, max(len(m.groups)-1, 0))
		case msg.Code == tea.KeyEnter || tab:
			m.active = len(m.groups) > 0
		}
	case tea.MouseMsg:
		return m.updateMouse(msg)
	}
	return nil
}

func closeSettings() tea.Msg { return CloseMsg{} }

func (m *Model) leaveGroup() tea.Cmd {
	cmd := m.groups[m.selected].Leave()
	m.active = false
	return cmd
}

// View draws the group list and the selected group's content.
func (m *Model) View() tea.View {
	box := m.box()
	w, h := ui.Size(box)
	x, y := max((m.cols-w)/2, 0), max((m.rows-h)/2, 0)
	canvas := make([]string, max(m.rows, 0))
	for i := range canvas {
		canvas[i] = strings.Repeat(" ", max(m.cols, 0))
	}
	content := ui.Overlay(strings.Join(canvas, "\n"), box, x, y)
	v := tea.NewView(content)
	v.MouseMode = tea.MouseModeCellMotion
	return v
}

func (m *Model) box() string {
	w := min(72, m.cols-4)
	if w < 4 {
		return ""
	}
	inner := w - 2
	muted := lipgloss.NewStyle().Foreground(m.theme.Muted)
	var body []string
	if len(m.groups) == 0 {
		body = []string{muted.Render("No settings groups yet.")}
	} else {
		rightWidth, listRows := m.groupSize()
		listWidth := groupListWidth(w)
		items := make([]ui.ListItem, len(m.groups))
		for i, group := range m.groups {
			items[i] = ui.ListItem{Cols: []string{group.Title()}}
		}
		list := strings.Split(ui.List(m.theme, ui.ListOptions{Items: items, Selected: m.selected, Width: listWidth, Height: listRows}), "\n")
		detail := strings.Split(m.groups[m.selected].View(m.theme, rightWidth, listRows), "\n")
		rows := make([]string, listRows)
		divider := lipgloss.NewStyle().Foreground(m.theme.Border).Render(m.theme.Glyphs.Vertical)
		for i := range rows {
			left, right := "", ""
			if i < len(list) {
				left = list[i]
			}
			if i < len(detail) {
				right = ansi.Truncate(detail[i], rightWidth, "")
			}
			left = ansi.Truncate(left, listWidth, "")
			left += strings.Repeat(" ", max(listWidth-ansi.StringWidth(left), 0))
			right += strings.Repeat(" ", max(rightWidth-ansi.StringWidth(right), 0))
			rows[i] = left + " " + divider + " " + right
		}
		body = append(body, rows...)
		if m.notice != "" {
			body = append(body, ansi.Truncate(muted.Render(m.notice), inner, ""))
		}
	}
	body = append(body, " "+ui.KeyHints(m.theme, m.footerHints(), inner-1))
	return ui.Panel(m.theme, ui.PanelOptions{Title: "Settings", Body: strings.Join(body, "\n"), Width: w})
}

func (m *Model) footerHints() []ui.Hint {
	if m.active {
		return []ui.Hint{{Key: "Tab or Esc", Desc: "back to groups"}}
	}
	closeHint := ui.Hint{Key: "Esc", Desc: "close"}
	if len(m.groups) == 0 {
		return []ui.Hint{closeHint}
	}
	return []ui.Hint{{Key: "Tab", Desc: "to group"}, closeHint}
}
