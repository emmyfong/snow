package chat

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/emmyfong/snow/internal/client/convrow"
	"github.com/emmyfong/snow/internal/client/ui"
	"github.com/emmyfong/snow/pkg/api"
)

// recentList holds the past conversations an empty chat offers.
type recentList struct {
	agent    string // the conversation the list belongs to; "" while there is none
	scope    string
	fallback bool // the session had no chats, so this is the folder list
	items    []api.ConversationInfo
	left     int  // older conversations the server left out to fit a frame
	loaded   bool // the server answered for the current scope
	sel      int
	want     *api.ConversationListRequest // what the session sends next, once
	shown    bool                         // the last draw had room for the list; keys act only on a list on screen
	hints    []ui.Hint                    // the hints drawn on the list's last row
}

// empty reports whether the conversation has no message yet, so the chat
// shows its recent conversations. A running turn or a queued message is
// not empty.
func (m *Model) empty() bool {
	return m.loaded && len(m.snap.Entries) == 0 && len(m.snap.Queue) == 0 && !m.snap.Running
}

// syncRecent keeps the list in step with the conversation in the pane. A
// new empty conversation asks for the list, once; a conversation with
// messages drops it.
func (m *Model) syncRecent() {
	switch {
	case !m.empty():
		m.recent = recentList{}
	case m.recent.agent != m.snap.Agent:
		m.recent = recentList{agent: m.snap.Agent}
		m.askRecent(api.ConversationScopeSession)
	}
}

func (m *Model) askRecent(scope string) {
	m.recent = recentList{agent: m.recent.agent, scope: scope, want: convrow.Request(m.snap.Pane, scope)}
	m.invalidate()
}

// ListRequest returns the request for the list of past conversations that
// the session should send, once, or nil.
func (m *Model) ListRequest() *api.ConversationListRequest {
	r := m.recent.want
	m.recent.want = nil
	return r
}

// RefreshConversations asks again for the empty chat's current list.
func (m *Model) RefreshConversations() {
	if m.empty() && m.recent.scope != "" {
		m.recent.want = convrow.Request(m.snap.Pane, m.recent.scope)
	}
}

// RecentChoice returns the selected row when the recent list is visible.
func (m *Model) RecentChoice() (api.ConversationInfo, bool) {
	r := &m.recent
	if r.shown && r.sel >= 0 && r.sel < len(r.items) {
		return r.items[r.sel], true
	}
	return api.ConversationInfo{}, false
}

// Conversations takes the server's list. A list for the scope the user has
// left, or for another pane, is dropped.
func (m *Model) Conversations(l *api.ConversationList) {
	r := &m.recent
	if !m.empty() || l.Pane != m.snap.Pane || !convrow.Matches(l, r.scope) {
		return
	}
	if l.EffectiveScope() == api.ConversationScopeSession && len(l.Items) == 0 {
		m.askRecent(api.ConversationScopeFolder)
		m.recent.fallback = true
		return
	}
	r.scope = l.EffectiveScope()
	r.items, r.left, r.loaded = l.Items, l.Truncated, true
	r.sel = min(r.sel, max(len(r.items)-1, 0))
	m.invalidate()
}

// recentKey handles the keys of the list. Ctrl+a cycles the scope.
// The row keys work while nothing is typed.
func (m *Model) recentKey(k tea.Key) (*api.ChatInput, bool) {
	r := &m.recent
	if !m.empty() || m.cmdOpen {
		return nil, false
	}
	m.draw() // so shown tells the list on screen now
	if !r.shown {
		return nil, false
	}
	switch {
	case k.Code == 'a' && k.Mod == tea.ModCtrl:
		m.askRecent(convrow.NextScope(r.scope))
		return nil, true
	case len(m.input) > 0 || len(r.items) == 0 || k.Mod != 0:
		return nil, false
	case k.Code == tea.KeyUp:
		r.sel = max(r.sel-1, 0)
	case k.Code == tea.KeyDown:
		r.sel = min(r.sel+1, len(r.items)-1)
	case k.Code == tea.KeyEnter:
		return m.resumeRow(r.sel), true
	case k.Code == tea.KeyDelete:
		m.asked = AskDeleteChat
		return nil, true
	default:
		return nil, false
	}
	m.invalidate()
	return nil, true
}

// resumeRow returns the input that resumes row i. The server moves focus
// to the pane that shows it when another pane does. A row for a file that
// cannot be read resumes nothing and says why.
func (m *Model) resumeRow(i int) *api.ChatInput {
	it := m.recent.items[i]
	if it.Err != "" {
		m.note = fmt.Sprintf("Cannot read %s: %s", ui.PlainLine(it.ID), ui.PlainLine(it.Err))
		return nil
	}
	in := m.chatInput(api.ChatInputResume, "")
	in.Conversation = it.ID
	return in
}

func (m *Model) clickRecentHint(x int) *api.ChatInput {
	indent := ui.TranscriptIndent(m.width)
	if hint, ok := ui.HintAt(m.recent.hints, m.width-indent, x-indent); ok {
		in, _ := m.recentKey(convrow.HintKey(hint.Key))
		return in
	}
	return nil
}

// drawRecent adds the list to the transcript being drawn: a heading, then
// the rows (or what there is instead of rows), then the keys. Rows past the
// room give way to "... N more". It adds nothing when there is no room for
// a heading and one row.
func (m *Model) drawRecent(indent int) {
	r := &m.recent
	r.shown = false
	width := m.width - indent
	room := m.transcriptHeight() - len(m.drawn.rows) - 1 // 1: the blank row above
	if !r.loaded || width < 10 || room < 3 {
		return // nothing until the server answers, so no text flashes by
	}
	muted := lipgloss.NewStyle().Foreground(m.th.Muted)
	lead := strings.Repeat(" ", indent)
	emit := func(row string, h hit) {
		if row != "" {
			row = lead + row
		}
		m.drawn.rows = append(m.drawn.rows, row)
		m.drawn.hits = append(m.drawn.hits, h)
	}
	emitHints := func(hints []ui.Hint) {
		r.hints = hints
		emit(ui.KeyHints(m.th, hints, width), hit{recentHint: true})
	}
	emit("", hit{})
	emit(muted.Render(convrow.ScopeName(r.scope)), hit{})
	if r.fallback && room >= 4 {
		emit(muted.Render(convrow.EmptySession), hit{})
		room--
	}
	r.shown = true
	toggle := ui.Hint{Key: "Ctrl+a", Desc: strings.ToLower(convrow.ScopeName(convrow.NextScope(r.scope)))}
	if len(r.items) == 0 {
		empty := "No conversations in this folder yet."
		if r.scope == api.ConversationScopeAll {
			empty = "No conversations yet."
		}
		emit(muted.Render(empty), hit{})
		emitHints([]ui.Hint{toggle})
		return
	}
	items := make([]ui.ListItem, len(r.items))
	for i, it := range r.items {
		it.Model = shortModel(it.Model)
		items[i] = convrow.Item(it, m.now(), r.scope)
	}
	opts := ui.ListOptions{Items: items, Selected: r.sel, Width: width, Height: room - 2}
	view, idx := ui.ListRows(m.th, opts)
	more := len(items) + r.left - (idx[len(idx)-1] - idx[0] + 1)
	if more > 0 && opts.Height > 1 {
		opts.Height--
		view, idx = ui.ListRows(m.th, opts)
		more = len(items) + r.left - (idx[len(idx)-1] - idx[0] + 1)
	} else {
		more = 0
	}
	for i, row := range strings.Split(view, "\n") {
		emit(row, hit{recent: idx[i] + 1})
	}
	if more > 0 {
		emit(muted.Render(fmt.Sprintf("... %d more", more)), hit{})
	}
	del := ui.Hint{Key: "Del", Desc: "delete"}
	hints := []ui.Hint{{Key: "Enter", Desc: "resume"}, del, toggle}
	if len(ui.HintSpans(hints, width)) < len(hints) {
		hints = []ui.Hint{{Key: "Ctrl+a", Desc: "scope"}, del}
	}
	emitHints(hints)
}

// shortModel drops the provider from a model name: the row has little room,
// and the heading of the list already says this is Snow's own chat.
func shortModel(name string) string {
	if _, model, ok := api.ParseModelName(name); ok {
		return model
	}
	return name
}
