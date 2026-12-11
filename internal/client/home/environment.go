package home

import (
	tea "charm.land/bubbletea/v2"
	"github.com/emmyfong/snow/internal/client/newsession"
	"github.com/emmyfong/snow/internal/client/picker"
	"github.com/emmyfong/snow/pkg/api"
	"strconv"
	"time"
)

type environmentTimeoutMsg struct{ id string }

func (m *Model) requestDialogRuntimes() tea.Cmd {
	m.runtimeListPending = true
	m.runtimeListSeq++
	m.runtimeListID = "home-new-session-" + strconv.FormatUint(m.runtimeListSeq, 10)
	choice := m.dialog.Choice()
	request := &api.RuntimeRequest{RequestID: m.runtimeListID, Agent: api.AgentClaude, Action: api.RuntimeList, Folder: choice.Folder, Profile: choice.Profile}
	m.dialog.ResetRuntimes()
	return func() tea.Msg { return SendMsg{Msg: request} }
}

func (m *Model) dialogInput(input func() picker.Result) tea.Cmd {
	before := m.dialog.Choice().Profile
	result := input()
	if request := m.dialog.NextFolderCompletionRequest(); request != nil {
		return tea.Batch(sendCmd(request), m.dialogResult(result))
	}
	if result == picker.Open && m.dialog.Choice().Profile != before {
		return m.requestDialogRuntimes()
	}
	return m.dialogResult(result)
}

func (m *Model) requestEnvironments() tea.Cmd {
	m.environmentRequest = "home-environments-" + strconv.FormatUint(m.runtimeListSeq, 10)
	id := m.environmentRequest
	folder := m.dialog.Choice().Folder
	return tea.Batch(func() tea.Msg { return SendMsg{Msg: &api.EnvironmentListRequest{RequestID: id, Folder: folder}} },
		tea.Tick(newsession.RequestTimeout, func(time.Time) tea.Msg { return environmentTimeoutMsg{id} }))
}
