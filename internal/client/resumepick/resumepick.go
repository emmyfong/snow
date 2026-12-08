// Package resumepick is the picker /resume opens. It asks for conversations
// in the session, folder, or all folders; the session sends its requests.
package resumepick

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/emmyfong/snow/internal/client/convrow"
	"github.com/emmyfong/snow/internal/client/listpick"
	"github.com/emmyfong/snow/internal/client/picker"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/internal/client/ui"
	"github.com/emmyfong/snow/pkg/api"
)

// Model is the open resume picker.
type Model struct {
	pane    int
	now     func() time.Time
	list    *listpick.Model
	items   []api.ConversationInfo
	scope   string
	pending *api.ConversationListRequest
}

// New opens the picker for chat pane. It starts with this session, and
// Request holds the first request for the list.
func New(pane int, now func() time.Time) *Model {
	m := &Model{pane: pane, now: now}
	m.list = listpick.New("Resume", nil)
	m.ask(api.ConversationScopeSession)
	return m
}

// ask clears the rows and requests a scope.
func (m *Model) ask(scope string) {
	m.scope, m.items = scope, nil
	m.list.SetRows(nil)
	m.list.SetNote("Loading conversations...")
	m.list.SetDetail("")
	m.list.SetTitle(title(scope, 0))
	m.pending = convrow.Request(m.pane, scope)
}

// title names the list and, when the server left conversations out, says
// how many.
func title(scope string, left int) string {
	t := "Resume · " + convrow.ScopeName(scope)
	if left > 0 {
		t += fmt.Sprintf(" · %d older not shown", left)
	}
	return t
}

// Request returns the list request the picker wants sent, once, or nil.
func (m *Model) Request() *api.ConversationListRequest {
	r := m.pending
	m.pending = nil
	return r
}

// Refresh asks again for the current list.
func (m *Model) Refresh() {
	m.pending = convrow.Request(m.pane, m.scope)
}

// SetList shows a server reply. A reply for the other scope, such as one
// that crossed a Ctrl+a, is ignored.
func (m *Model) SetList(l *api.ConversationList) {
	if l.Pane != m.pane || !convrow.Matches(l, m.scope) {
		return
	}
	if l.EffectiveScope() == api.ConversationScopeSession && len(l.Items) == 0 {
		m.ask(api.ConversationScopeFolder)
		m.list.SetDetail(convrow.EmptySession)
		return
	}
	m.scope, m.items = l.EffectiveScope(), l.Items
	m.list.SetTitle(title(m.scope, l.Truncated))
	sel := m.list.Selected()
	rows := make([]ui.ListItem, len(l.Items))
	for i, it := range l.Items {
		rows[i] = convrow.Item(it, m.now(), m.scope)
	}
	m.list.SetItems(rows)
	m.list.Select(max(sel, 0))
	if m.scope == api.ConversationScopeAll {
		m.list.SetNote("No saved conversations.")
	} else {
		m.list.SetNote("No saved conversations in this folder.")
	}
}

// Key handles one key press. Ctrl+a cycles the scope.
func (m *Model) Key(k tea.Key) picker.Result {
	if k.Code == 'a' && k.Mod == tea.ModCtrl {
		m.ask(convrow.NextScope(m.scope))
		return picker.Open
	}
	return m.list.Key(k)
}

// Click handles a left click at window cell x, y.
func (m *Model) Click(th theme.Theme, cols, rows, x, y int) picker.Result {
	return m.list.Click(th, cols, rows, x, y)
}

// HintKey returns the key for a clicked hint at window cell x, y.
func (m *Model) HintKey(th theme.Theme, cols, rows, x, y int) (tea.Key, bool) {
	if hint, ok := m.list.HintAt(th, cols, rows, x, y); ok {
		return convrow.HintKey(hint.Key), true
	}
	return tea.Key{}, false
}

// View draws the picker centered on a window of cols by rows cells.
func (m *Model) View(th theme.Theme, cols, rows int) (box string, x, y int) {
	hints := []ui.Hint{{Key: "Enter", Desc: "resume"}}
	if len(m.items) > 0 {
		hints = append(hints, ui.Hint{Key: "Del", Desc: "delete"})
	}
	m.list.SetHints(append(hints,
		ui.Hint{Key: "Ctrl+a", Desc: strings.ToLower(convrow.ScopeName(convrow.NextScope(m.scope)))},
		ui.Hint{Key: "Esc", Desc: "close"},
	))
	return m.list.View(th, cols, rows)
}

// Choice returns the selected conversation, and false with none.
func (m *Model) Choice() (api.ConversationInfo, bool) {
	if i := m.list.Selected(); i >= 0 && i < len(m.items) {
		return m.items[i], true
	}
	return api.ConversationInfo{}, false
}
