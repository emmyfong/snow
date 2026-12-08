// Package menu builds popup menus with shortcuts from the active key table.
package menu

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/emmyfong/snow/internal/client/keys"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/internal/client/ui"
)

// Item is one row: a label, the shortcut that does the same by keyboard
// ("" when no key is bound), and the action it runs.
type Item struct {
	Label    string
	Shortcut string
	Action   string
}

// paneActions are the actions the pane menu offers, in order.
var paneActions = []string{"split-right", "split-down", "new-claude", "new-agent", "open-pane", "zoom", "even-out", "layout-picker", "move-pane", keys.CopyPaneReference, "new-window", "rename-window", "close-pane", "close-window", "sessions", "choose-agent", "inbox", "command-prompt", "detach"}

type rowSpec struct{ label, action string }

func buildItems(t *keys.Table, rows []rowSpec) []Item {
	items := make([]Item, 0, len(rows))
	for _, row := range rows {
		shortcut := ""
		if !strings.HasPrefix(row.action, "/") {
			shortcut = t.Shortcut(row.action)
		}
		items = append(items, Item{Label: row.label, Shortcut: shortcut, Action: row.action})
	}
	return items
}

// PaneItems returns the pane menu's items. Labels and shortcuts come from
// the key table, so a rebound key shows its new name.
func PaneItems(t *keys.Table) []Item {
	rows := make([]rowSpec, 0, len(paneActions))
	for _, name := range paneActions {
		a, ok := keys.ActionByName(name)
		if !ok {
			continue
		}
		rows = append(rows, rowSpec{label: a.Desc, action: name})
	}
	return buildItems(t, rows)
}

// Result is what a key press or a click did to the menu.
type Result int

// Results.
const (
	Open   Result = iota // the menu stays open
	Chosen               // Action holds the chosen action
	Closed               // the user dismissed the menu
)

// Model is one open menu.
type Model struct {
	items      []Item
	selected   int
	x, y       int // where the user clicked
	scrollable bool
}

// New opens a menu for items at screen cell x, y.
func New(items []Item, x, y int) *Model { return &Model{items: items, x: x, y: y} }

// Selected returns the index of the highlighted item.
func (m *Model) Selected() int { return m.selected }

// Action returns the chosen item's action. It is valid after a Result of
// Chosen.
func (m *Model) Action() string {
	if m.selected < 0 || m.selected >= len(m.items) {
		return ""
	}
	return m.items[m.selected].Action
}

// Key handles one key press: arrows or j and k move, Enter chooses, Escape
// closes.
func (m *Model) Key(k tea.Key) Result {
	n := len(m.items)
	switch {
	case k.Code == tea.KeyEscape:
		return Closed
	case k.Code == tea.KeyEnter:
		if n == 0 {
			return Closed
		}
		return Chosen
	case n == 0:
	case k.Code == tea.KeyUp || k.Text == "k":
		m.selected = (m.selected - 1 + n) % n
	case k.Code == tea.KeyDown || k.Text == "j":
		m.selected = (m.selected + 1) % n
	}
	return Open
}

// Click handles a left click at screen cell x, y on a screen of cols by rows
// cells. A click on an item chooses it, a click on the frame does nothing,
// and a click anywhere else closes the menu.
func (m *Model) Click(th theme.Theme, cols, rows, x, y int) Result {
	box, bx, by := m.View(th, cols, rows)
	if box == "" {
		return Closed
	}
	w, h := ui.Size(box)
	if x < bx || x >= bx+w || y < by || y >= by+h {
		return Closed
	}
	if i := y - by - 1; x > bx && x < bx+w-1 && i >= 0 && i < h-2 {
		first, last, scrolling := m.viewport(rows)
		if scrolling {
			if i == 0 {
				m.selected = max(first-(last-first), 0)
				return Open
			}
			if i == last-first+1 {
				m.selected = min(last+(last-first)-1, len(m.items)-1)
				return Open
			}
			i--
		}
		if first+i < last {
			m.selected = first + i
			return Chosen
		}
	}
	return Open
}

// View draws the menu for a screen of cols by rows cells and returns the
// box with the cell where its top-left corner goes: at the click, moved left
// and up as far as needed to stay on screen. It returns "" when nothing
// fits.
func (m *Model) View(th theme.Theme, cols, rows int) (box string, x, y int) {
	if len(m.items) == 0 {
		return "", 0, 0
	}
	first, last, scrolling := m.viewport(rows)
	if first == last {
		return "", 0, 0
	}
	labelW, hintW := 0, 0
	for _, it := range m.items {
		labelW = max(labelW, ansi.StringWidth(it.Label))
		hintW = max(hintW, ansi.StringWidth(it.Shortcut))
	}
	var items, hints []string
	selected := m.selected - first
	if scrolling {
		items = append(items, "Scroll up")
		hints = append(hints, "Up")
		labelW = max(labelW, ansi.StringWidth("Scroll down"))
		hintW = max(hintW, ansi.StringWidth("Down"))
		selected++
	}
	for _, it := range m.items[first:last] {
		items = append(items, it.Label)
		hints = append(hints, it.Shortcut)
	}
	if scrolling {
		items = append(items, "Scroll down")
		hints = append(hints, "Down")
	}

	// Frame, pointer, label, a gap, the hint, and a margin.
	width := 2 + ansi.StringWidth(th.Glyphs.Pointer) + labelW + 1
	if hintW > 0 {
		width += 2 + hintW
	}
	width = min(width, cols)
	height := len(items) + 2
	if width < 4 || height > rows {
		// A menu that cannot show every item is no use; the keys still work.
		return "", 0, 0
	}
	box = ui.Popup(th, ui.PopupOptions{Items: items, Hints: hints, Selected: selected, Width: width})
	x = max(min(m.x, cols-width), 0)
	y = max(min(m.y, rows-height), 0)
	return strings.TrimRight(box, "\n"), x, y
}
