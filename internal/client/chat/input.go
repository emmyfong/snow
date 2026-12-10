package chat

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/emmyfong/snow/internal/client/keys"
	"github.com/emmyfong/snow/pkg/api"
)

// Key handles a key press in the focused chat pane and returns what to
// send to the server, or nil. Enter sends the message; Shift+Enter,
// Alt+Enter, and Ctrl+J add a line, since some terminals cannot tell
// Shift+Enter from Enter. Esc interrupts a running turn. PgUp, PgDn, Up,
// and Down scroll the transcript; any key that edits returns to the
// latest text. Tab and Shift+Tab select a tool cell, and Enter then
// expands or collapses it. Ctrl+T opens or closes the task list. While an
// approval waits, its box takes the
// keys first, but only Tab and Shift+Tab while the input holds text. An
// open question's box does the same; see questionKey.
func (m *Model) Key(k tea.Key) *api.ChatInput {
	if !m.loaded {
		return nil
	}
	defer m.syncCommands()
	if k.Code == 't' && k.Mod == tea.ModCtrl {
		m.toggleTasks()
		return nil
	}
	if p := m.pending(); p != nil {
		if in, ok := m.approvalKey(p, k); ok {
			return in
		}
	} else if q := m.question(); q != nil {
		if in, ok := m.questionKey(q, k); ok {
			return in
		}
	}
	if in, ok := m.errorKey(k); ok {
		return in
	}
	m.syncCommands()
	if m.cmdOpen {
		if in, ok := m.commandKey(k); ok {
			return in
		}
	}
	m.syncAt()
	if in, ok := m.atKey(k); ok {
		return in
	}
	if in, ok := m.recentKey(k); ok {
		return in
	}
	switch {
	case m.selected != "" && k.Code == tea.KeyEnter && k.Mod == 0:
		m.expanded[m.selected] = !m.expanded[m.selected]
		m.invalidate()
		m.reveal(m.selected)
		return nil
	case m.selected != "" && k.Code == tea.KeyEscape:
		m.selected = ""
		m.invalidate()
		return nil
	case k.Code == tea.KeyTab && k.Mod == tea.ModShift:
		m.selectTool(1)
		return nil
	case k.Code == tea.KeyTab:
		m.selectTool(-1)
		return nil
	}
	switch {
	case k.Code == tea.KeyEnter && k.Mod&(tea.ModShift|tea.ModAlt) != 0, k.Code == 'j' && k.Mod == tea.ModCtrl:
		m.insert("\n")
	case k.Code == tea.KeyEnter:
		if m.submitBlocked && !m.loginCommand() {
			m.note = "Connect a runtime before sending a task. Type /login to choose a connection."
			return nil
		}
		return m.submit()
	case k.Code == tea.KeyEscape:
		if m.snap.Running {
			return m.chatInput(api.ChatInputInterrupt, "")
		}
	case k.Code == tea.KeyPgUp:
		m.Scroll(max(m.transcriptHeight()-1, 1))
	case k.Code == tea.KeyPgDown:
		m.Scroll(-max(m.transcriptHeight()-1, 1))
	case k.Code == tea.KeyUp:
		m.Scroll(1)
	case k.Code == tea.KeyDown:
		m.Scroll(-1)
	default:
		text, cursor, ok := keys.EditAt(m.input, m.cursor, k)
		if !ok {
			return nil
		}
		// An edit gives the keyboard back to the message and shows the
		// latest text; End shows it too.
		changed := !slices.Equal(text, m.input)
		if changed {
			m.unselect()
		}
		m.input, m.cursor = text, cursor
		if changed || k.Code == tea.KeyEnd {
			m.Follow()
		}
		m.syncAt()
	}
	return nil
}

// Paste adds pasted text where the cursor is. Line breaks stay in the
// message; they do not send it.
func (m *Model) Paste(text string) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	m.insert(strings.ReplaceAll(text, "\r", "\n"))
	m.syncAt()
}

// Retry returns the input that runs the failed turn again.
func (m *Model) Retry() *api.ChatInput { return m.chatInput(api.ChatInputRetry, "") }

func (m *Model) insert(text string) {
	m.unselect()
	m.input, m.cursor = keys.InsertAt(m.input, m.cursor, text)
	m.Follow()
}

// submit sends the typed message, unless it is blank. During a turn the
// server queues it.
func (m *Model) submit() *api.ChatInput {
	if m.commanding() {
		return m.runCommand()
	}
	text := string(m.input)
	switch {
	case strings.TrimSpace(text) == "":
		return nil
	case m.snap.Model == "" && !m.providerReady:
		m.note = "Connect a provider first. Type /login to save a key."
		m.invalidate()
		return nil
	case m.snap.Model == "":
		m.note = "Choose a model first. Type /model, or /model provider/model."
		return nil
	case len(text) > api.MaxChatMessage:
		m.note = fmt.Sprintf("Message too long: at most %d KiB. Shorten it, or save it to a file and name the file.", api.MaxChatMessage>>10)
		return nil
	case m.snap.Running && len(m.snap.Queue) >= api.MaxChatQueue:
		m.note = fmt.Sprintf("%d messages already wait for this turn. Send this one after it ends.", len(m.snap.Queue))
		return nil
	}
	m.input, m.cursor = nil, 0
	m.Follow()
	return m.chatInput(api.ChatInputMessage, text)
}

func (m *Model) chatInput(kind, text string) *api.ChatInput {
	return &api.ChatInput{Pane: m.snap.Pane, Agent: m.snap.Agent, Kind: kind, Text: text}
}

// Scroll moves the transcript by rows: up, toward older text, when rows
// is positive. It stops at the first and the latest row.
func (m *Model) Scroll(rows int) {
	m.scroll = min(max(m.scroll+rows, 0), max(len(m.transcriptRows())-m.transcriptHeight(), 0))
}

// unselect gives the keyboard back to the message being typed.
func (m *Model) unselect() {
	if m.selected != "" {
		m.selected = ""
		m.invalidate()
	}
}

// Note returns a note for the status bar about the last key, such as why a
// message was not sent, once, or "".
func (m *Model) Note() string {
	n := m.note
	m.note = ""
	return n
}

// Follow returns to the latest text, and keeps to it as new text comes.
func (m *Model) Follow() { m.scroll = 0 }
