package session

import (
	"strconv"

	tea "charm.land/bubbletea/v2"
	"github.com/emmyfong/snow/internal/client/keys"
	"github.com/emmyfong/snow/internal/client/newsession"
	"github.com/emmyfong/snow/internal/client/picker"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/pkg/api"
)

// handler runs one action. k is the key that triggered it, or the zero key
// when the mouse did. Send-prefix does not use it: it sends the prefix key,
// which may differ from the key that ran it.
type handler func(m *Model, k tea.Key) tea.Cmd

// handlers maps each action name in internal/client/keys to what it does on
// this screen.
var handlers = buildHandlers()

var dirArgs = map[string]string{
	"left": api.DirLeft, "right": api.DirRight, "up": api.DirUp, "down": api.DirDown,
}

func buildHandlers() map[string]handler {
	h := map[string]handler{
		"split-right": func(m *Model, _ tea.Key) tea.Cmd {
			m.openPicker("Split right", api.Command{Op: api.OpSplit, Args: map[string]string{api.ArgDir: api.DirRight}})
			return nil
		},
		"split-down": func(m *Model, _ tea.Key) tea.Cmd {
			m.openPicker("Split down", api.Command{Op: api.OpSplit, Args: map[string]string{api.ArgDir: api.DirDown}})
			return nil
		},
		"new-window": func(m *Model, _ tea.Key) tea.Cmd {
			m.openPicker("New window", api.Command{Op: api.OpNewWindow, Args: map[string]string{}})
			return nil
		},
		"next-window":    func(m *Model, _ tea.Key) tea.Cmd { m.send(&api.Command{Op: api.OpNextWindow}); return nil },
		"prev-window":    func(m *Model, _ tea.Key) tea.Cmd { m.send(&api.Command{Op: api.OpPrevWindow}); return nil },
		"rename-window":  func(m *Model, _ tea.Key) tea.Cmd { m.startRename(); return nil },
		"close-pane":     func(m *Model, _ tea.Key) tea.Cmd { m.confirmClosePane(); return nil },
		"close-window":   func(m *Model, _ tea.Key) tea.Cmd { m.confirmCloseWindow(); return nil },
		"zoom":           func(m *Model, _ tea.Key) tea.Cmd { m.paneCommand(api.OpZoom); return nil },
		"even-out":       func(m *Model, _ tea.Key) tea.Cmd { m.paneCommand(api.OpEven); return nil },
		"detach":         func(*Model, tea.Key) tea.Cmd { return func() tea.Msg { return DetachMsg{} } },
		"sessions":       func(m *Model, _ tea.Key) tea.Cmd { return m.openSessions() },
		"choose-agent":   func(m *Model, _ tea.Key) tea.Cmd { return m.openBoard() },
		"inbox":          func(m *Model, _ tea.Key) tea.Cmd { return m.openInbox() },
		"new-agent":      func(m *Model, _ tea.Key) tea.Cmd { return m.openAgentLaunch(0) },
		"command-prompt": func(m *Model, _ tea.Key) tea.Cmd { return m.openPrompt() },
		"copy-mode": func(m *Model, _ tea.Key) tea.Cmd {
			if m.focusedOwn() != nil {
				return m.ShowError("Scroll mode works in terminal panes. Scroll a chat with the wheel or PgUp.")
			}
			m.enterCopy()
			return nil
		},
		"new-chat":   func(m *Model, _ tea.Key) tea.Cmd { m.newChat(); return nil },
		"new-claude": func(m *Model, _ tea.Key) tea.Cmd { m.newClaude(); return nil },
		"layout-picker": func(m *Model, _ tea.Key) tea.Cmd {
			if p := m.focused(); p != nil {
				return m.openLayoutPicker(p.ID)
			}
			return nil
		},
		"move-pane":            func(m *Model, _ tea.Key) tea.Cmd { return m.openMovePicker() },
		keys.CopyPaneReference: func(m *Model, _ tea.Key) tea.Cmd { return m.copyPaneReference() },
		"open-pane": func(m *Model, _ tea.Key) tea.Cmd {
			if p := m.focused(); p != nil {
				return m.openKindPicker(p.ID)
			}
			return nil
		},
		"model-picker": func(m *Model, _ tea.Key) tea.Cmd {
			if p := m.focused(); p != nil {
				return m.openModelPicker(p.ID)
			}
			return nil
		},
		keys.SendPrefix: func(m *Model, _ tea.Key) tea.Cmd { m.sendKey(m.prefixKey); return nil },
	}
	for i := range 10 {
		h["select-window-"+strconv.Itoa(i)] = func(m *Model, _ tea.Key) tea.Cmd {
			m.send(&api.Command{Op: api.OpSelectWindow, Target: i})
			return nil
		}
	}
	for name, dir := range dirArgs {
		h["focus-"+name] = func(m *Model, _ tea.Key) tea.Cmd {
			m.paneCommand(api.OpFocus, api.ArgDir, dir)
			return nil
		}
		for suffix, cells := range map[string]string{"": "1", "-5": "5"} {
			h["resize-"+name+suffix] = func(m *Model, _ tea.Key) tea.Cmd {
				m.paneCommand(api.OpResize, api.ArgDir, dir, api.ArgCells, cells)
				return nil
			}
		}
	}
	return h
}

// run does the action called name. It is how a key and, later, the mouse
// reach the same behavior.
func (m *Model) run(name string, k tea.Key) tea.Cmd {
	if h := handlers[name]; h != nil {
		return h(m, k)
	}
	return nil
}

func (m *Model) openNewWindow() tea.Cmd {
	folder, profile := "", ""
	if p := m.focused(); p != nil {
		folder, profile = p.Folder, p.Profile
	}
	pick := newsession.New(folder)
	pick.SetSize(m.cols, m.windowRows())
	if box, _, _ := pick.View(m.theme, m.cols, m.windowRows()); box == "" {
		return m.ShowError("Window too small for the new-session dialog")
	}
	m.windowRuntimeSeq++
	m.windowRuntimeRequest = "new-window-claude-" + strconv.FormatUint(m.windowRuntimeSeq, 10)
	m.newWindowRuntimes = nil
	m.windowRuntimePending = true
	m.send(&api.RuntimeRequest{RequestID: m.windowRuntimeRequest, Agent: api.AgentClaude, Action: api.RuntimeList, Folder: folder, Profile: profile})
	o := &overlay{
		popup: pick,
		key: func(k tea.Key) picker.Result {
			return m.windowDialogInput(pick, func() picker.Result { return pick.Key(k) })
		},
		click: func(th theme.Theme, cols, rows, x, y int) picker.Result {
			return m.windowDialogInput(pick, func() picker.Result { return pick.Click(th, cols, rows, x, y) })
		},
		paste: pick.Paste,
		done: func(result picker.Result) tea.Cmd {
			m.windowEnvironmentRequest = ""
			if result != picker.Accepted {
				return nil
			}
			choice := pick.Choice()
			kind := api.PaneTerminal
			m.pendingWindowRuntime = ""
			if choice.Start == newsession.StartClaudeCode && choice.Connection != "" {
				kind = api.PaneChat
				m.pendingWindowRuntime = choice.Connection
			}
			m.newPreset = choice.Layout
			if m.layout != nil {
				m.winCount = len(m.layout.Windows)
			}
			m.newWindowPending = true
			args := map[string]string{api.ArgFolder: choice.Folder, api.ArgKind: kind}
			if choice.Profile != "" {
				args[api.ArgProfile] = choice.Profile
				args[api.ArgCheckFolder] = "true"
			}
			if choice.Start == newsession.StartShell {
				args[api.ArgHostShell] = "true"
			}
			m.send(&api.Command{Op: api.OpNewWindow, Args: args})
			return nil
		},
	}
	if cmd := m.showOverlay(o, "new window"); cmd != nil {
		return cmd
	}
	return m.windowEnvironments(pick)
}

func (m *Model) applyPendingWindowLayout(layout *api.Layout) {
	if len(layout.Windows) <= m.winCount {
		return
	}
	m.newWindowPending = false
	w := m.shown()
	if w == nil || len(w.Panes) == 0 {
		return
	}
	if m.pendingWindowRuntime != "" {
		for _, pane := range w.Panes {
			if pane.Kind == api.PaneChat {
				m.pendingRuntime, m.pendingRuntimePane = m.pendingWindowRuntime, pane.ID
				m.pendingWindowRuntime = ""
				break
			}
		}
	}
	if m.newPreset == "" {
		return
	}
	name := m.newPreset
	m.newPreset = ""
	m.send(&api.Command{Op: api.OpLayout, Target: w.Panes[0].ID, Args: map[string]string{api.ArgName: name}})
}
