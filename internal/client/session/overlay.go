package session

import (
	tea "charm.land/bubbletea/v2"
	"github.com/emmyfong/snow/internal/client/chat"
	"github.com/emmyfong/snow/internal/client/command"
	"github.com/emmyfong/snow/internal/client/helppanel"
	"github.com/emmyfong/snow/internal/client/modepick"
	"github.com/emmyfong/snow/internal/client/picker"
	"github.com/emmyfong/snow/internal/client/resumepick"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/pkg/api"
)

// overlay is a popup that takes the keys and the clicks until it closes:
// the mode picker, the resume picker, and the help panel over a chat pane,
// and the agents board. A feature gives it three functions, so the session
// holds one field for all of them.
type overlay struct {
	popup
	pane  int // the chat pane it serves, or 0; it closes with the pane
	key   func(k tea.Key) picker.Result
	click func(th theme.Theme, cols, rows, x, y int) picker.Result
	// done runs once, when key or click returns anything but Open.
	done func(r picker.Result) tea.Cmd
	// agents, when set, takes each new agent list from the server.
	agents func([]api.AgentInfo)
	// log, when set, takes the server's agent messages and exchanges.
	log func([]api.AgentMessage, []api.AgentChain)
	// paste, when set, takes pasted text; without it a paste is dropped.
	paste func(string)
}

// conversationPane is an own pane that has a conversation to resume into
// and a mode to set, such as a chat.
type conversationPane interface {
	Mode() string
	ModeInput(mode string) *api.ChatInput
	ResumeInput(conversation string) *api.ChatInput
}

// showOverlay opens o, or says the window is too small for what.
func (m *Model) showOverlay(o *overlay, what string) tea.Cmd {
	if box, _, _ := o.View(m.theme, m.cols, m.windowRows()); box == "" {
		return m.ShowError("Window too small for " + what)
	}
	m.over = o
	return nil
}

// overKey sends a key to the open overlay.
func (m *Model) overKey(k tea.Key) tea.Cmd {
	if m.resume != nil && k.Code == tea.KeyDelete && k.Mod == 0 {
		if it, ok := m.resume.Choice(); ok {
			return m.confirmConversationDelete(it)
		}
		return nil
	}
	return m.overResult(m.over.key(k))
}

// overMouse handles the mouse while an overlay is open: a left click
// chooses or closes, a right click closes, and the rest is ignored.
func (m *Model) overMouse(msg tea.MouseMsg) tea.Cmd {
	click, ok := msg.(tea.MouseClickMsg)
	if !ok {
		return nil
	}
	if click.Button != tea.MouseLeft {
		return m.overResult(picker.Cancelled)
	}
	y := click.Y - m.areaTop()
	if m.resume != nil {
		if k, ok := m.resume.HintKey(m.theme, m.cols, m.windowRows(), click.X, y); ok {
			return m.overKey(k)
		}
	}
	return m.overResult(m.over.click(m.theme, m.cols, m.windowRows(), click.X, y))
}

// overResult closes the overlay on any result but Open, then lets it act.
func (m *Model) overResult(r picker.Result) tea.Cmd {
	if r == picker.Open {
		return nil
	}
	o := m.over
	m.over, m.resume = nil, nil
	if o.done == nil {
		return nil
	}
	return o.done(r)
}

// overlayOver draws the open overlay over content, the window area of rows
// rows.
func (m *Model) overlayOver(content string, rows int) string {
	if m.over == nil {
		return content
	}
	return m.overlayPopup(content, m.over, rows)
}

// openResume shows the picker of past conversations over chat pane id.
func (m *Model) openResume(id int) tea.Cmd {
	c, ok := m.own[id].(conversationPane)
	if !ok {
		return m.ShowError("/resume works in chat panes.")
	}
	pick := resumepick.New(id, m.now)
	o := &overlay{
		pane:  id,
		popup: pick,
		key: func(k tea.Key) picker.Result {
			r := pick.Key(k)
			if req := pick.Request(); req != nil {
				m.send(req)
			}
			return r
		},
		click: pick.Click,
		done: func(r picker.Result) tea.Cmd {
			if it, ok := pick.Choice(); ok && r == picker.Accepted {
				m.send(c.ResumeInput(it.ID))
			}
			return nil
		},
	}
	if cmd := m.showOverlay(o, "the conversation list"); m.over != o {
		return cmd
	}
	m.resume = pick
	m.send(pick.Request())
	return nil
}

// openModePicker shows the approval mode picker over chat pane id.
func (m *Model) openModePicker(id int) tea.Cmd {
	c, ok := m.own[id].(conversationPane)
	if !ok {
		return m.ShowError("/mode works in chat panes.")
	}
	if m.runtimeApprovalMode(id) {
		return m.ShowError("Claude Code uses its own approval rules. Snow offers one-time Yes or No; persistent grants and direct-API modes are unavailable.")
	}
	pick := modepick.New(c.Mode())
	return m.showOverlay(&overlay{
		pane:  id,
		popup: pick,
		key:   pick.Key,
		click: pick.Click,
		done: func(r picker.Result) tea.Cmd {
			if mode := pick.Choice(); mode != "" && r == picker.Accepted {
				m.send(c.ModeInput(mode))
			}
			return nil
		},
	}, "the mode picker")
}

// helpView is the help panel as a popup.
type helpView struct{}

func (helpView) View(th theme.Theme, cols, rows int) (string, int, int) {
	return helppanel.Panel(th, cols, rows, command.Grouped(command.In(command.Chat)), chat.HelpKeys)
}

// openHelp shows the chat's commands and keys. Any key or click closes it.
func (m *Model) openHelp(id int) tea.Cmd {
	anything := func(tea.Key) picker.Result { return picker.Cancelled }
	return m.showOverlay(&overlay{
		pane:  id,
		popup: helpView{},
		key:   anything,
		click: func(theme.Theme, int, int, int, int) picker.Result { return picker.Cancelled },
	}, "the help panel")
}

// setConversationList gives the open resume picker the server's list.
func (m *Model) setConversationList(l *api.ConversationList) {
	if m.resume != nil {
		m.resume.SetList(l)
		if req := m.resume.Request(); req != nil {
			m.send(req)
		}
	}
}
