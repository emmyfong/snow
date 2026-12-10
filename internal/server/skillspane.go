package server

import (
	"context"
	"fmt"
	"github.com/emmyfong/snow/internal/clauderuntime"
	"github.com/emmyfong/snow/internal/files"
	"github.com/emmyfong/snow/internal/skills"
	"github.com/emmyfong/snow/pkg/api"
)

const skillsApplies = "Changes apply on the next Claude process start. Existing conversation instructions remain."

func skillsKind() sideKind { return sideKind{Name: api.PaneSkills, Title: "Skills", Open: openSkills} }

type skillsPane struct {
	conv   string
	state  api.SkillsState
	jobs   chan skillJob
	cancel context.CancelFunc
	done   chan struct{}
}

func openSkills(ctx sideContext) (sidePane, error) {
	run, cancel := context.WithCancel(context.Background())
	p := &skillsPane{conv: ctx.Conversation, state: api.SkillsState{Loading: true, Scope: "project", Applies: skillsApplies}, jobs: make(chan skillJob, 1), cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(p.done)
		worker := &skillsWorker{ctx: ctx}
		read := func() { st := readSkills(ctx); ctx.Apply(func() { p.state = st }) }
		read()
		for {
			select {
			case <-run.Done():
				return
			case job := <-p.jobs:
				st := worker.run(job)
				ctx.Apply(func() { p.state = st })
			}
		}
	}()
	return p, nil
}

// Conversation implements conversationSide for saved sessions.
func (p *skillsPane) Conversation() string { return p.conv }

func (p *skillsPane) State() api.SideState { st := p.state; return &st }

type skillJob struct{ action, name string }

func (p *skillsPane) Act(action string, args map[string]string) error {
	switch action {
	case "toggle":
		p.state.NoticeTitle = "Skill control unavailable"
		p.state.Notice = "Claude Code has no verified on/off control. Enabled state and observed use are unavailable."
		return nil
	case "copy", "review", "replace", "refresh":
		if action != "refresh" {
			if err := skills.ValidName(args["name"]); err != nil {
				return err
			}
		}
		if p.state.Loading {
			return fmt.Errorf("skills are still busy")
		}
		select {
		case p.jobs <- skillJob{action: action, name: args["name"]}:
			p.state.Loading = true
		default:
		}
		return nil
	}
	return fmt.Errorf("the skills pane has no action %q", action)
}
func (p *skillsPane) Close() error { p.cancel(); <-p.done; return nil }

func readSkills(ctx sideContext) api.SkillsState {
	st := api.SkillsState{Scope: "project", Applies: skillsApplies, Connection: "unavailable (no connection selected)"}
	global, err := skills.GlobalDir()
	if err != nil {
		st.NoticeTitle = "Skill list unavailable"
		st.Notice = err.Error()
		return st
	}
	st.Global, st.Project = global, skills.ProjectDir(ctx.Folder)
	project := skills.ProjectDir(files.OSPath(ctx.Folder, ctx.Distro))
	rows, err := skills.Rows(global, project)
	if err != nil {
		st.NoticeTitle = "Skill list unavailable"
		st.Notice = err.Error()
		return st
	}
	id, err := savedSkillConnection(ctx)
	if err == nil && id != "" {
		var profile clauderuntime.Profile
		profile, err = paneClaudeProfile(ctx.ConnectionRoot, id)
		if err == nil {
			st.Connection = clauderuntime.SkillDir(profile)
			if profile.Distro != "" {
				st.Connection += " (unavailable from this host)"
			}
			switch {
			case profile.Distro != "" || ctx.Distro != "":
				st.Applies += " Claude skill loading in WSL is unavailable."
			case projectSkillsAllowed(ctx.SkillProjects, ctx.Folder, ctx.Distro):
				st.Applies += " This folder is opted in for native Claude. Live invocation requires runtime confirmation."
			default:
				st.Applies += " Enable this folder for native Claude in [chat] claude_skill_projects."
			}
		}
	}
	if err != nil {
		st.NoticeTitle = "Skill list unavailable"
		st.Notice = err.Error()
	}
	for _, row := range rows {
		st.Rows = append(st.Rows, api.SkillRow{Name: row.Name, Copy: string(row.Status), State: "unknown", Reason: row.Reason})
	}
	if err := st.Validate(); err != nil {
		st.Rows = nil
		st.NoticeTitle = "Skill list unavailable"
		st.Notice = err.Error()
	}
	return st
}

func savedSkillConnection(ctx sideContext) (string, error) {
	if ctx.ConnectionID != "" || ctx.Conversation == "" || ctx.Conversations == nil {
		return ctx.ConnectionID, nil
	}
	loaded, err := ctx.Conversations.Load(ctx.Conversation)
	if err != nil {
		return "", fmt.Errorf("read the skills pane's conversation: %w", err)
	}
	if loaded.Meta.Runtime != nil && loaded.Meta.Runtime.Kind == "claude-code" {
		return loaded.Meta.Runtime.Connection, nil
	}
	return "", nil
}

func runSkillJob(ctx sideContext, job skillJob) api.SkillsState {
	return (&skillsWorker{ctx: ctx}).run(job)
}
