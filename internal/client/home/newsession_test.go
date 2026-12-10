package home

import (
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/emmyfong/snow/internal/client/newsession"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/pkg/api"
)

func TestOpenNewSessionFromEnter(t *testing.T) {
	m := screen(80, 24)
	m.SetFolder("/work/api")
	cmd := m.Update(press(tea.KeyEnter))
	if cmd == nil || m.dialog == nil {
		t.Fatalf("empty Enter: dialog open %v, command %v; want dialog and runtime request", m.dialog != nil, cmd)
	}
	sent, ok := dialogRuntimeCommand(t, cmd).(SendMsg)
	request, requestOK := sent.Msg.(*api.RuntimeRequest)
	if !ok || !requestOK || request.Pane != 0 || request.Agent != api.AgentClaude || request.Action != api.RuntimeList || request.Folder != "/work/api" {
		t.Fatalf("new-session request = %#v, want a Claude list request for /work/api", sent)
	}
	if got := m.dialog.Choice().Folder; got != "/work/api" {
		t.Fatalf("dialog folder = %q, want /work/api", got)
	}
	typeText(m, "work")
	if cmd := m.Update(press(tea.KeyEnter)); cmd == nil {
		t.Fatal("dialog Enter returned no OpenMsg command")
	} else if got, ok := cmd().(OpenMsg); !ok || got != (OpenMsg{Create: true, Dir: "/work/apiwork", Runtime: newsession.StartShell}) {
		t.Fatalf("dialog Enter produced %#v, want numbered session in edited folder", got)
	}
}

func TestNewSessionEscCloses(t *testing.T) {
	m := screen(80, 24)
	before := m.View().Content
	m.openNewSession()
	if cmd := m.Update(press(tea.KeyEscape)); cmd != nil || m.dialog != nil {
		t.Fatalf("Esc: dialog open %v, command %v; want closed without quitting", m.dialog != nil, cmd)
	}
	if got := m.View().Content; got != before {
		t.Fatal("closing the dialog changed the home page underneath it")
	}
}

func TestRuntimeReadinessRefusalDoesNotChangeHome(t *testing.T) {
	m := screen(80, 24)
	m.SetFolder("/work")
	before := m.View().Content
	m.openNewSession()
	m.Update(&api.Error{Code: api.CodeBadCommand, Message: api.ErrInvalidRuntime.Error()})
	if m.dialog == nil || m.notice != "" {
		t.Fatalf("readiness refusal changed dialog=%v notice=%q", m.dialog != nil, m.notice)
	}
	m.Update(press(tea.KeyEscape))
	if got := m.View().Content; got != before {
		t.Fatal("closing the dialog after a readiness refusal changed the home page")
	}
}

func TestHomeReceivesClaudeReadiness(t *testing.T) {
	m := screen(80, 24)
	m.SetFolder("/work")
	request := dialogRuntimeCommand(t, m.openNewSession()).(SendMsg).Msg.(*api.RuntimeRequest)
	m.Update(&api.RuntimeConnections{Pane: 0, Agent: api.AgentClaude, RequestID: request.RequestID,
		Connections: []api.RuntimeConnection{{ID: "conn", Status: api.RuntimeStatusSignedIn, Ready: true}}})
	box, _, _ := m.dialog.View(m.theme, 80, 24)
	if !strings.Contains(ansi.Strip(box), "Claude Code") {
		t.Fatalf("home did not pass ready connection to the dialog:\n%s", ansi.Strip(box))
	}
}

func TestHomeFolderCompletionRequestAndReply(t *testing.T) {
	m := screen(80, 24)
	m.SetFolder("/work/al")
	m.openNewSession()
	cmd := m.Update(press(tea.KeyTab))
	msg := cmd()
	sent, found := msg.(SendMsg)
	if !found {
		if batch, batched := msg.(tea.BatchMsg); batched {
			for _, command := range batch {
				if candidate, candidateFound := command().(SendMsg); candidateFound {
					sent, found = candidate, true
					break
				}
			}
		}
	}
	if !found {
		t.Fatalf("folder lookup command = %T", msg)
	}
	request, ok := sent.Msg.(*api.FolderCompleteRequest)
	if !ok || request.Text != "/work/al" {
		t.Fatalf("folder lookup request %+v", sent.Msg)
	}
	m.Update(&api.FolderCompletion{RequestID: request.RequestID, Text: request.Text, Matches: []string{"alpha"}})
	if got := m.dialog.Choice().Folder; got != filepath.FromSlash("/work/alpha/") {
		t.Fatalf("completed folder %q", got)
	}
}

func TestReadyReplyKeepsMinimumHeightHomeDialogVisible(t *testing.T) {
	m := screen(80, 15)
	m.SetFolder("/work")
	m.SetSize(80, 15)
	request := dialogRuntimeCommand(t, m.openNewSession()).(SendMsg).Msg.(*api.RuntimeRequest)
	m.Update(&api.RuntimeConnections{Pane: 0, Agent: api.AgentClaude, RequestID: request.RequestID,
		Connections: []api.RuntimeConnection{{ID: "ready", Status: api.RuntimeStatusSignedIn, Ready: true}}})
	if m.dialog == nil {
		t.Fatal("ready Claude reply closed the new-session dialog at minimum height")
	}
	box, _, _ := m.dialog.View(m.theme, 80, 15)
	if box == "" {
		t.Fatal("ready Claude reply made the dialog invisible at minimum height")
	}
}

func TestHomeRechecksClaudeReadinessForEachDialog(t *testing.T) {
	m := screen(80, 24)
	m.runtimes = []api.RuntimeConnection{{ID: "previous", Status: api.RuntimeStatusSignedIn, Ready: true}}
	m.openNewSession()
	box, _, _ := m.dialog.View(m.theme, 80, 24)
	if strings.Contains(ansi.Strip(box), "Claude Code") {
		t.Fatal("new dialog showed stale Claude readiness before its current check")
	}
}

func TestNewSessionTooSmallShowsNotice(t *testing.T) {
	m := screen(20, 10)
	m.openNewSession()
	if m.dialog != nil || m.notice == "" {
		t.Fatalf("too-small window: dialog %v, notice %q", m.dialog != nil, m.notice)
	}
}

func TestNewSessionOverHomeGolden80x24(t *testing.T)  { newSessionOverHomeGolden(t, 80, 24) }
func TestNewSessionOverHomeGolden120x40(t *testing.T) { newSessionOverHomeGolden(t, 120, 40) }

func newSessionOverHomeGolden(t *testing.T, cols, rows int) {
	m := screen(cols, rows)
	m.SetFolder("/work/api")
	m.Update(press(tea.KeyEnter))
	m.Update(&api.RuntimeConnections{Agent: api.AgentClaude, RequestID: m.runtimeListID})
	golden.RequireEqual(t, m.View().Content)
}

func TestNewSessionCommand(t *testing.T) {
	m := screen(80, 24, session("work", 0, 0))
	typeText(m, "/new")
	if cmd := m.Update(press(tea.KeyEnter)); cmd == nil || m.dialog == nil {
		t.Fatalf("/new: dialog open %v, command %v; want dialog and runtime request", m.dialog != nil, cmd)
	}

	m = screen(80, 24)
	typeText(m, "/new work")
	if got := open(t, m.Update(press(tea.KeyEnter))); got != (OpenMsg{Session: "work", Create: true}) {
		t.Fatalf("/new work opened %+v, want named session", got)
	}
}

func TestNewSessionClickAcceptsChoice(t *testing.T) {
	m := screen(80, 24)
	m.SetFolder("/work")
	m.dialog = nil
	m.openNewSession()
	box, x, y := m.dialog.View(m.theme, 80, 24)
	if box == "" {
		t.Fatal("new-session dialog did not render")
	}
	// Enter in the footer accepts by mouse, matching the keyboard action.
	plain := strings.Split(ansi.Strip(box), "\n")
	var clickX, clickY int
	for row, line := range plain {
		if col := strings.Index(line, "Enter start"); col >= 0 {
			clickX, clickY = x+col+2, y+row
			break
		}
	}
	if clickY == 0 {
		t.Fatal("dialog has no Enter hint")
	}
	if cmd := m.Update(tea.MouseClickMsg{X: clickX, Y: clickY, Button: tea.MouseLeft}); cmd == nil {
		t.Fatal("clicking the Enter hint returned no OpenMsg")
	} else if got, ok := cmd().(OpenMsg); !ok || got != (OpenMsg{Create: true, Dir: "/work", Runtime: newsession.StartShell}) {
		t.Fatalf("click produced %#v, want numbered session in /work", got)
	}
}

// dialogRuntimeCommand reads the first command in the dialog-opening batch.
// The other commands send the environment request and start its deadline.
func dialogRuntimeCommand(t *testing.T, cmd tea.Cmd) tea.Msg {
	t.Helper()
	batch, ok := cmd().(tea.BatchMsg)
	if !ok || len(batch) == 0 {
		t.Fatalf("opening command is not a batch")
	}
	return batch[0]()
}

func TestNewSessionSendsEnvironmentList(t *testing.T) {
	m := screen(80, 24)
	m.SetFolder(`/work/api`)
	commands := m.openNewSession()().(tea.BatchMsg)
	envCommands := commands[1]().(tea.BatchMsg)
	request := envCommands[0]().(SendMsg).Msg.(*api.EnvironmentListRequest)
	if request.Folder != "/work/api" || request.RequestID == "" {
		t.Fatal(request)
	}
	oldRuntime := m.runtimeListID
	cmd := m.Update(&api.EnvironmentList{RequestID: request.RequestID, Options: []api.Environment{{Label: "This machine", Profile: "host"}, {Label: "WSL Ubuntu", Profile: "Ubuntu", Distro: "Ubuntu"}}, Selected: 1})
	if box, _, _ := m.dialog.View(theme.Default(), 80, 24); !strings.Contains(ansi.Strip(box), "Shell in Ubuntu") {
		t.Fatalf("home dialog does not name its WSL start row:\n%s", ansi.Strip(box))
	}
	req := cmd().(SendMsg).Msg.(*api.RuntimeRequest)
	if req.Profile != "Ubuntu" {
		t.Fatal(req)
	}
	m.Update(&api.RuntimeConnections{Agent: api.AgentClaude, RequestID: oldRuntime, Connections: []api.RuntimeConnection{{ID: "stale", Status: api.RuntimeStatusSignedIn, Ready: true}}})
	if m.dialog.Choice().Connection != "" {
		t.Fatal("stale ready connection accepted")
	}
	m.Update(&api.RuntimeConnections{Agent: api.AgentClaude, RequestID: req.RequestID, Connections: []api.RuntimeConnection{{ID: "current", Status: api.RuntimeStatusSignedIn, Ready: true}}})
	cmd = m.Update(press(tea.KeyTab))
	folderRequest := cmd().(SendMsg).Msg.(*api.FolderCompleteRequest)
	m.Update(&api.FolderCompletion{RequestID: folderRequest.RequestID, Text: folderRequest.Text})
	cmd = m.Update(press(tea.KeyUp))
	if req := cmd().(SendMsg).Msg.(*api.RuntimeRequest); req.Profile != "host" {
		t.Fatal(req)
	}
	if got := open(t, m.Update(press(tea.KeyEnter))); got.Profile != "host" {
		t.Fatal(got)
	}
}

func TestEnvironmentTimeoutIgnoresLateReply(t *testing.T) {
	m := screen(80, 24)
	m.openNewSession()
	id := m.environmentRequest
	m.Update(environmentTimeoutMsg{id: id})
	m.Update(&api.EnvironmentList{RequestID: id, Options: []api.Environment{{Profile: "late"}}})
	box, _, _ := m.dialog.View(m.theme, 80, 24)
	if !strings.Contains(ansi.Strip(box), "Snow did not answer. Try again.") || m.dialog.Choice().Profile != "" {
		t.Fatal(ansi.Strip(box))
	}
	if got := open(t, m.Update(press(tea.KeyEnter))); !got.Create || got.Profile != "" {
		t.Fatal(got)
	}
	m.openNewSession()
	id = m.environmentRequest
	m.Update(press(tea.KeyEscape))
	m.openNewSession()
	m.Update(environmentTimeoutMsg{id: id})
	box, _, _ = m.dialog.View(m.theme, 80, 24)
	if strings.Contains(ansi.Strip(box), "Snow did not answer") {
		t.Fatal("stale timeout affected new dialog")
	}
}
