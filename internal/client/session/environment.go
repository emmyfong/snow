package session

import (
	tea "charm.land/bubbletea/v2"
	"github.com/emmyfong/snow/internal/client/newsession"
	"github.com/emmyfong/snow/internal/client/picker"
	"github.com/emmyfong/snow/pkg/api"
	"strconv"
	"time"
)

type windowEnvironmentTimeoutMsg struct{ id string }

func (m *Model) requestWindowRuntimes(pick *newsession.Model) {
	m.windowRuntimeSeq++
	m.windowRuntimeRequest = "new-window-claude-" + strconv.FormatUint(m.windowRuntimeSeq, 10)
	m.windowRuntimePending = true
	m.newWindowRuntimes = nil
	pick.ResetRuntimes()
	choice := pick.Choice()
	m.send(&api.RuntimeRequest{RequestID: m.windowRuntimeRequest, Agent: api.AgentClaude, Action: api.RuntimeList, Folder: choice.Folder, Profile: choice.Profile})
}
func (m *Model) windowDialogInput(pick *newsession.Model, input func() picker.Result) picker.Result {
	before := pick.Choice().Profile
	result := input()
	if request := pick.NextFolderCompletionRequest(); request != nil {
		m.send(request)
	}
	if result == picker.Open && pick.Choice().Profile != before {
		m.requestWindowRuntimes(pick)
	}
	return result
}
func (m *Model) windowEnvironments(pick *newsession.Model) tea.Cmd {
	m.windowEnvironmentRequest = "new-window-environments-" + strconv.FormatUint(m.windowRuntimeSeq, 10)
	id := m.windowEnvironmentRequest
	m.send(&api.EnvironmentListRequest{RequestID: id, Folder: pick.Choice().Folder})
	return tea.Tick(newsession.RequestTimeout, func(time.Time) tea.Msg { return windowEnvironmentTimeoutMsg{id} })
}
