package server

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"

	"github.com/emmyfong/snow/pkg/api"
)

// ErrInvalidAgentTask means an agents pane task stop is incomplete or stale.
var ErrInvalidAgentTask = errors.New("server: invalid agent task")

// agentsKind is the session's live list of agents.
func agentsKind() sideKind {
	return sideKind{Name: api.PaneAgents, Title: "Agents", Open: func(sideContext) (sidePane, error) {
		return &agentsPane{}, nil
	}}
}

type agentsPane struct {
	tasks []api.AgentTasks
}

func (p *agentsPane) State() api.SideState {
	tasks := make([]api.AgentTasks, len(p.tasks))
	for i, group := range p.tasks {
		tasks[i] = api.AgentTasks{Pane: group.Pane, Tasks: slices.Clone(group.Tasks)}
	}
	return api.AgentsState{Tasks: tasks}
}

func (*agentsPane) Act(action string, _ map[string]string) error {
	return fmt.Errorf("the agents pane has no action %q", action)
}

func (p *agentsPane) stopInput(args map[string]string) (api.ChatInput, error) {
	if len(args) != 3 {
		return api.ChatInput{}, fmt.Errorf("%w: the stop action needs a chat pane, task, and run", ErrInvalidAgentTask)
	}
	chatPane, err := strconv.Atoi(args[api.AgentsArgChatPane])
	if err != nil || chatPane < 1 {
		return api.ChatInput{}, fmt.Errorf("%w: the stop action has no chat pane", ErrInvalidAgentTask)
	}
	id, run := args[api.AgentsArgTask], args[api.AgentsArgRun]
	if id == "" {
		return api.ChatInput{}, fmt.Errorf("%w: the stop action has no task ID", ErrInvalidAgentTask)
	}
	if run == "" {
		return api.ChatInput{}, fmt.Errorf("%w: Claude did not identify this task run; stop is unavailable: no run identity", ErrInvalidAgentTask)
	}
	for _, group := range p.tasks {
		if group.Pane != chatPane {
			continue
		}
		for _, task := range group.Tasks {
			if task.ID != id {
				continue
			}
			if task.Run != run || task.State == "stopping" || terminalRuntimeTask(task.State) {
				return api.ChatInput{}, fmt.Errorf("%w: task %q is no longer available to stop", ErrInvalidAgentTask, id)
			}
			return api.ChatInput{Pane: chatPane, Kind: api.ChatInputStopTask, ID: id, Run: run}, nil
		}
	}
	return api.ChatInput{}, fmt.Errorf("%w: task %q is not in the agents pane", ErrInvalidAgentTask, id)
}

func terminalRuntimeTask(state string) bool {
	switch state {
	case "completed", "failed", "killed", "stopped":
		return true
	default:
		return false
	}
}

// stopTask applies a selected task stop to its chat without blocking the
// model goroutine.
func (st *state) stopTask(c *client, side *pane, action *api.SidePaneAction) {
	agents, ok := side.side.(*agentsPane)
	if !ok {
		st.enqueue(c, &api.Error{Code: api.CodeBadCommand, Message: "invalid agents pane state"})
		return
	}
	in, err := agents.stopInput(action.Args)
	if err != nil {
		st.enqueue(c, &api.Error{Code: api.CodeCommandFailed, Message: err.Error()})
		return
	}
	chat := st.paneOf(c, in.Pane)
	if chat == nil || chat.chat == nil || chat.chat.snap.Runtime == nil || chat.chat.snap.Runtime.Kind != "claude-code" {
		st.enqueue(c, &api.Error{Code: api.CodeCommandFailed, Message: "the task's Claude Code chat is no longer open"})
		return
	}
	found := false
	for _, task := range chat.chat.snap.Runtime.Tasks {
		if task.ID == in.ID && task.Run == in.Run && task.State != "stopping" && !terminalRuntimeTask(task.State) {
			found = true
			break
		}
	}
	if !found {
		st.enqueue(c, &api.Error{Code: api.CodeCommandFailed, Message: fmt.Sprintf("task %q is no longer available to stop", in.ID)})
		return
	}
	in.Agent = chat.chat.snap.Agent
	go st.srv.chatInput(c, &in)
}

func (*agentsPane) Close() error { return nil }

// syncAgentsPane publishes the runtime tasks in sess to its agents panes.
func (st *state) syncAgentsPane(sess *session) {
	tasks := runtimeTasks(sess)
	for _, w := range sess.windows {
		for _, id := range slices.Sorted(maps.Keys(w.panes)) {
			p := w.panes[id]
			if p.sideKind != api.PaneAgents {
				continue
			}
			agents, ok := p.side.(*agentsPane)
			if !ok || sameAgentTasks(agents.tasks, tasks) {
				continue
			}
			agents.tasks = cloneAgentTasks(tasks)
			p.sideRev++
		}
	}
}

func runtimeTasks(sess *session) []api.AgentTasks {
	var out []api.AgentTasks
	for _, w := range sess.windows {
		for _, id := range slices.Sorted(maps.Keys(w.panes)) {
			p := w.panes[id]
			if p.chat == nil || p.chat.snap.Runtime == nil || p.chat.snap.Runtime.Kind != "claude-code" || len(p.chat.snap.Runtime.Tasks) == 0 {
				continue
			}
			out = append(out, api.AgentTasks{Pane: id, Tasks: slices.Clone(p.chat.snap.Runtime.Tasks)})
		}
	}
	return out
}

func cloneAgentTasks(tasks []api.AgentTasks) []api.AgentTasks {
	out := make([]api.AgentTasks, len(tasks))
	for i, group := range tasks {
		out[i] = api.AgentTasks{Pane: group.Pane, Tasks: slices.Clone(group.Tasks)}
	}
	return out
}

func sameAgentTasks(a, b []api.AgentTasks) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Pane != b[i].Pane || !slices.Equal(a[i].Tasks, b[i].Tasks) {
			return false
		}
	}
	return true
}
