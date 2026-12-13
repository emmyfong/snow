package session

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/emmyfong/snow/pkg/api"
)

// chatScreen returns a screen of cols by rows with a terminal pane on the
// left and a chat pane, focused, on the right.
func chatScreen(t *testing.T, cols, rows int) (*Model, *recorder) {
	t.Helper()
	r := &recorder{}
	m := New(r.send)
	m.now = fixedClock
	m.SetSize(cols, rows)
	left := cols / 2
	m.Update(&api.Layout{Session: "work", Active: 1, Windows: []api.WindowInfo{{Index: 1, Name: "sh", Panes: []api.PaneInfo{
		{ID: 1, Kind: api.PaneTerminal, Rect: api.Rect{Y: 1, W: left, H: rows - 3}, Profile: "sh"},
		{ID: 2, Kind: api.PaneChat, Rect: api.Rect{X: left + 1, Y: 1, W: cols - left - 1, H: rows - 3}, Profile: "sh", Focused: true},
	}}}})
	m.Update(&api.PaneUpdate{Pane: 1, Lines: []api.LineUpdate{{Row: 0, Text: "$ go test ./..."}, {Row: 1, Text: "ok    snow/internal/server"}}})
	m.Update(&api.ChatSnapshot{Pane: 2, Agent: "c1", Conversation: "c1", Model: "anthropic/claude-sonnet-5-5", Mode: "ask", State: api.ChatStateIdle})
	return m, r
}

func chatEvent(e api.ChatEvent) *api.ChatEvent { e.Pane, e.Agent = 2, "c1"; return &e }

func lastChatInput(r *recorder) *api.ChatInput {
	for i := len(r.sent) - 1; i >= 0; i-- {
		if in, ok := r.sent[i].(*api.ChatInput); ok {
			return in
		}
	}
	return nil
}

// TestSessionRoutesKeysToChat: keys typed in a focused chat go to the chat,
// not to api.Input; Enter sends a ChatInput; Ctrl+b d still detaches.
func TestSessionRoutesKeysToChat(t *testing.T) {
	m, r := chatScreen(t, 100, 30)
	for _, k := range []tea.KeyPressMsg{press('h', 0, "h"), press('i', 0, "i"), press(tea.KeyEnter, 0, "")} {
		m.Update(k)
	}
	if len(r.keys()) != 0 {
		t.Fatalf("keys reached a terminal: %v", r.keys())
	}
	if in := lastChatInput(r); in == nil || in.Text != "hi" || in.Pane != 2 || in.Agent != "c1" {
		t.Fatalf("sent %+v", in)
	}
	m.Update(tea.PasteMsg{Content: "pasted"})
	if len(r.keys()) != 0 || !strings.Contains(ansi.Strip(content(m)), "pasted") {
		t.Fatal("paste did not reach the chat input")
	}
	m.Update(ctrlB)
	cmd := m.Update(press('d', 0, "d"))
	if cmd == nil {
		t.Fatal("Ctrl+b d did nothing in a chat")
	}
	if _, ok := cmd().(DetachMsg); !ok {
		t.Fatal("Ctrl+b d did not detach")
	}
}

// TestSessionChatStreams: events after the snapshot draw in the chat, and a
// running turn keeps a spinner tick going.
func TestSessionChatStreams(t *testing.T) {
	m, r := chatScreen(t, 100, 30)
	cmd := m.Update(chatEvent(api.ChatEvent{Kind: api.ChatEventTurnStarted, Turn: 1, Text: "hi"}))
	if cmd == nil {
		t.Fatal("no spinner tick while a turn runs")
	}
	m.Update(chatEvent(api.ChatEvent{Kind: api.ChatEventText, Text: "hello there"}))
	if s := ansi.Strip(content(m)); !strings.Contains(s, "hello there") || !strings.Contains(s, "Esc interrupt") {
		t.Fatalf("screen:\n%s", s)
	}
	m.Update(press(tea.KeyEscape, 0, ""))
	if in := lastChatInput(r); in == nil || in.Kind != api.ChatInputInterrupt {
		t.Fatalf("Esc sent %+v", in)
	}
}

// TestSessionNewChat: the new-chat action, which a config can bind, splits
// the focused pane with a chat. Ctrl+b a opens Claude Code instead.
func TestSessionNewChat(t *testing.T) {
	m, r := newPrefixScreen(t)
	m.run("new-chat", tea.Key{})
	c := lastCommand(t, r)
	if c.Op != api.OpSplit || c.Args[api.ArgKind] != api.PaneChat || c.Args[api.ArgDir] != api.DirRight {
		t.Fatalf("sent %+v", c)
	}
}

// TestChatPaneSkipsCopyMode: copy mode does not open over a chat pane; the
// wheel scrolls the chat instead.
func TestChatPaneSkipsCopyMode(t *testing.T) {
	m, r := chatScreen(t, 100, 30)
	m.Update(ctrlB)
	m.Update(press('[', 0, "["))
	if m.copy != nil {
		t.Fatal("copy mode opened over a chat")
	}
	m.Update(tea.MouseWheelMsg(tea.Mouse{X: 80, Y: 5, Button: tea.MouseWheelUp}))
	if m.copy != nil {
		t.Fatal("the wheel opened copy mode over a chat")
	}
	for _, s := range r.sent {
		if _, ok := s.(*api.ScrollbackRequest); ok {
			t.Fatal("a chat asked for terminal history")
		}
	}
}

// TestSessionDropsGoneChats: a layout without the chat pane forgets it.
func TestSessionDropsGoneChats(t *testing.T) {
	m, _ := chatScreen(t, 100, 30)
	m.Update(&api.Layout{Session: "work", Active: 1, Windows: []api.WindowInfo{{Index: 1, Panes: []api.PaneInfo{{ID: 1, Rect: api.Rect{W: 100, H: 29}, Focused: true}}}}})
	if len(m.own) != 0 {
		t.Fatalf("panes %v", m.own)
	}
}

func chatSessionGolden(t *testing.T, cols, rows int) {
	m, _ := chatScreen(t, cols, rows)
	m.Update(chatEvent(api.ChatEvent{Kind: api.ChatEventTurnStarted, Turn: 1, Text: "Why did the server test fail?"}))
	m.Update(chatEvent(api.ChatEvent{Kind: api.ChatEventText, Text: "It passed on the second run. The first run timed out while the shell started."}))
	m.Update(chatEvent(api.ChatEvent{Kind: api.ChatEventTurnEnded, Turn: 1, Reason: api.ChatEndDone}))
	for _, r := range "run it again" {
		m.Update(press(r, 0, string(r)))
	}
	golden.RequireEqual(t, m.View().Content)
}

func TestChatSessionGolden80x24(t *testing.T)  { chatSessionGolden(t, 80, 24) }
func TestChatSessionGolden120x40(t *testing.T) { chatSessionGolden(t, 120, 40) }

// TestChatAskOpensLogin: choosing Log in after a rejected key opens the
// login picker and asks the server for the key state.
func TestChatAskOpensLogin(t *testing.T) {
	m, r := chatScreen(t, 100, 30)
	m.Update(chatEvent(api.ChatEvent{Kind: api.ChatEventTurnStarted, Turn: 1, Text: "hi"}))
	m.Update(chatEvent(api.ChatEvent{Kind: api.ChatEventTurnEnded, Turn: 1, Reason: api.ChatEndFailed,
		Error: &api.ChatError{Code: api.ChatErrBadKey, Message: "key rejected", Choices: []string{api.ChatChoiceLogin}}}))
	sent := len(r.sent)
	m.Update(press(tea.KeyEnter, 0, ""))
	if len(r.sent) != sent+1 {
		t.Fatalf("sent %+v", r.sent[sent:])
	}
	if _, ok := r.sent[len(r.sent)-1].(*api.AuthListRequest); !ok {
		t.Fatalf("sent %+v, want an auth list request", r.sent[sent:])
	}
	if m.authPick == nil {
		t.Fatal("choosing Log in did not open the login picker")
	}
}

// TestChatSurvivesZoom: zooming another pane hides the chat, and
// unzooming brings it back with its transcript and keys.
func TestChatSurvivesZoom(t *testing.T) {
	m, r := chatScreen(t, 100, 30)
	m.Update(chatEvent(api.ChatEvent{Kind: api.ChatEventTurnStarted, Turn: 1, Text: "remember me"}))
	m.Update(&api.Layout{Session: "work", Active: 1, Windows: []api.WindowInfo{{Index: 1, Name: "sh", Zoomed: true, Panes: []api.PaneInfo{
		{ID: 1, Kind: api.PaneTerminal, Rect: api.Rect{W: 100, H: 29}, Profile: "sh", Focused: true},
	}}}})
	m.Update(&api.Layout{Session: "work", Active: 1, Windows: []api.WindowInfo{{Index: 1, Name: "sh", Panes: []api.PaneInfo{
		{ID: 1, Kind: api.PaneTerminal, Rect: api.Rect{W: 50, H: 29}, Profile: "sh"},
		{ID: 2, Kind: api.PaneChat, Rect: api.Rect{X: 51, W: 49, H: 29}, Profile: "sh", Focused: true},
	}}}})
	if !strings.Contains(ansi.Strip(content(m)), "remember me") {
		t.Fatalf("the chat lost its transcript:\n%s", ansi.Strip(content(m)))
	}
	m.Update(press(tea.KeyEscape, 0, ""))
	if in := lastChatInput(r); in == nil || in.Kind != api.ChatInputInterrupt {
		t.Fatalf("keys did not reach the chat: %+v", in)
	}
}

// TestChatPaneByKind: a pane the layout lists as a chat draws as a chat,
// with no terminal under it, before its snapshot comes; typed keys go
// nowhere until then.
func TestChatPaneByKind(t *testing.T) {
	r := &recorder{}
	m := New(r.send)
	m.now = fixedClock
	m.SetSize(100, 30)
	m.Update(&api.Layout{Session: "work", Active: 1, Windows: []api.WindowInfo{{Index: 1, Panes: []api.PaneInfo{
		{ID: 3, Kind: api.PaneChat, Rect: api.Rect{W: 100, H: 29}, Focused: true},
	}}}})
	if m.own[3] == nil {
		t.Fatal("no chat pane from the layout")
	}
	m.Update(press('x', 0, "x"))
	m.Update(press(tea.KeyEnter, 0, ""))
	if len(r.sent) != 0 || len(r.keys()) != 0 {
		t.Fatalf("sent %+v before the snapshot", r.sent)
	}
	m.Update(&api.ChatSnapshot{Pane: 3, Agent: "c9", Model: "fake/model-1", Mode: "ask"})
	if s := ansi.Strip(content(m)); !strings.Contains(s, "fake/model-1") {
		t.Fatalf("screen:\n%s", s)
	}
}

// longChat fills the chat with a turn of numbered lines.
func longChat(m *Model) {
	m.Update(chatEvent(api.ChatEvent{Kind: api.ChatEventTurnStarted, Turn: 1, Text: "count"}))
	for i := range 60 {
		m.Update(chatEvent(api.ChatEvent{Kind: api.ChatEventText, Text: fmt.Sprintf("line %d\n\n", i)}))
	}
}

// TestSessionChatMouse: the wheel scrolls the chat under it, a click on a
// choice of the approval box answers with pane-relative coordinates, and a
// click on an unfocused chat focuses it and then reaches it.
func TestSessionChatMouse(t *testing.T) {
	t.Run("wheel", func(t *testing.T) {
		m, _ := chatScreen(t, 100, 30)
		longChat(m)
		bottom := ansi.Strip(content(m))
		if !strings.Contains(bottom, "line 59") {
			t.Fatalf("the chat does not follow new text:\n%s", bottom)
		}
		m.Update(tea.MouseWheelMsg(tea.Mouse{X: 80, Y: 5, Button: tea.MouseWheelUp}))
		up := ansi.Strip(content(m))
		if up == bottom || strings.Contains(up, "line 59") {
			t.Fatalf("wheel up did not scroll the chat:\n%s", up)
		}
		m.Update(tea.MouseWheelMsg(tea.Mouse{X: 80, Y: 5, Button: tea.MouseWheelDown}))
		if got := ansi.Strip(content(m)); got != bottom {
			t.Fatalf("wheel down did not return to the latest text:\n%s", got)
		}
	})
	t.Run("approval choice", func(t *testing.T) {
		m, r := chatScreen(t, 100, 30)
		in := json.RawMessage(`{"path":"a.go","content":"x"}`)
		m.Update(chatEvent(api.ChatEvent{Kind: api.ChatEventTurnStarted, Turn: 1, Text: "write it"}))
		m.Update(chatEvent(api.ChatEvent{Kind: api.ChatEventToolCall, Tool: &api.ChatTool{ID: "w1", Name: "write", Input: in}}))
		m.Update(chatEvent(api.ChatEvent{Kind: api.ChatEventApproval, Approval: &api.ChatApproval{ID: "w1", Tool: "write", Input: in}}))
		m.Update(chatEvent(api.ChatEvent{Kind: api.ChatEventState, State: api.ChatStateApproval}))
		clickLabel(t, m, " Yes ", leftClick)
		got := lastChatInput(r)
		if got == nil || got.Kind != api.ChatInputAnswer || got.ID != "w1" || got.Decision != api.ChatDecisionYes {
			t.Fatalf("sent %+v", got)
		}
	})
	t.Run("unfocused", func(t *testing.T) {
		m, r := chatScreen(t, 100, 30)
		m.Update(&api.Layout{Session: "work", Active: 1, Windows: []api.WindowInfo{{Index: 1, Name: "sh", Panes: []api.PaneInfo{
			{ID: 1, Kind: api.PaneTerminal, Rect: api.Rect{W: 50, H: 29}, Profile: "sh", Focused: true},
			{ID: 2, Kind: api.PaneChat, Rect: api.Rect{X: 51, W: 49, H: 29}, Profile: "sh"},
		}}}})
		m.Update(click(80, 10))
		if c := lastCommand(t, r); c.Op != api.OpFocus || c.Target != 2 {
			t.Fatalf("sent %+v, want focus on the chat", c)
		}
		for _, s := range r.sent {
			if mo, ok := s.(*api.Mouse); ok {
				t.Fatalf("a click on a chat reached a terminal: %+v", mo)
			}
		}
	})
}

func listRequests(r *recorder) (n int, last *api.ConversationListRequest) {
	for _, m := range r.sent {
		if q, ok := m.(*api.ConversationListRequest); ok {
			n, last = n+1, q
		}
	}
	return n, last
}

// TestEmptyChatListsConversations: an empty chat asks the server for its
// recent conversations, shows the reply, and Enter resumes the selected one.
func TestEmptyChatListsConversations(t *testing.T) {
	m, r := chatScreen(t, 100, 30)
	if n, q := listRequests(r); n != 1 || q.Pane != 2 || q.All {
		t.Fatalf("%d list requests, last %+v; want one for pane 2", n, q)
	}
	m.Update(&api.ConversationList{Pane: 2, Items: []api.ConversationInfo{
		{ID: "c9", Title: "tidy the layout code", Model: "anthropic/claude-sonnet-5-5", LastActivity: fixedClock(), Turns: 3},
	}})
	if s := ansi.Strip(content(m)); !strings.Contains(s, "tidy the layout code") {
		t.Fatalf("the list did not show:\n%s", s)
	}
	m.Update(press(tea.KeyEnter, 0, ""))
	if in := lastChatInput(r); in == nil || in.Kind != api.ChatInputResume || in.Conversation != "c9" {
		t.Fatalf("Enter sent %+v, want a resume of c9", in)
	}
	m.Update(press('a', tea.ModCtrl, ""))
	if n, q := listRequests(r); n != 2 || !q.All {
		t.Fatalf("Ctrl+a: %d list requests, last %+v; want a second one for every folder", n, q)
	}
}

// TestEmptyChatListFollowsNewConversation: a new empty conversation in the
// pane asks for the list again, and the same one does not.
func TestEmptyChatListFollowsNewConversation(t *testing.T) {
	m, r := chatScreen(t, 100, 30)
	before, _ := listRequests(r)
	m.Update(&api.ChatSnapshot{Pane: 2, Agent: "c2", Conversation: "c2", Model: "anthropic/claude-sonnet-5-5", State: api.ChatStateIdle})
	if n, _ := listRequests(r); n != before+1 {
		t.Fatalf("%d list requests after /new, want %d", n, before+1)
	}
	m.Update(&api.ChatSnapshot{Pane: 2, Agent: "c2", Conversation: "c2", Model: "m", State: api.ChatStateIdle})
	if n, _ := listRequests(r); n != before+1 {
		t.Fatalf("%d list requests after the same conversation again, want %d", n, before+1)
	}
}

func TestPastedFileReferenceRequestsRefresh(t *testing.T) {
	m, r := chatScreen(t, 100, 30)
	m.Update(&api.ChatSnapshot{Pane: 2, Folder: "/project", Agent: "c1", Conversation: "c1"})
	m.Update(&api.FileList{Pane: 2, Folder: "/project"})
	r.sent = nil
	m.Update(tea.PasteMsg{Content: "@main"})
	for _, msg := range r.sent {
		if req, ok := msg.(*api.FileListRequest); ok && req.Pane == 2 {
			return
		}
	}
	t.Fatal("pasting a file reference did not request a fresh list")
}
