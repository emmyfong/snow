package server

import (
	"context"
	"fmt"
	"github.com/emmyfong/snow/internal/clauderuntime"
	"github.com/emmyfong/snow/internal/files"
	"github.com/emmyfong/snow/internal/skills"
	"github.com/emmyfong/snow/pkg/api"
	"path/filepath"
)

const skillsApplies = "Future runtime discovery; changes do not erase existing conversation instructions."

func skillsKind() sideKind { return sideKind{Name: api.PaneSkills, Title: "Skills", Open: openSkills} }

type skillsPane struct {
	state  api.SkillsState
	jobs   chan string
	cancel context.CancelFunc
	done   chan struct{}
}

func openSkills(ctx sideContext) (sidePane, error) {
	run, cancel := context.WithCancel(context.Background())
	p := &skillsPane{state: api.SkillsState{Loading: true, Scope: "project", Applies: skillsApplies}, jobs: make(chan string, 1), cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(p.done)
		read := func() { st := readSkills(ctx); ctx.Apply(func() { p.state = st }) }
		read()
		for {
			select {
			case <-run.Done():
				return
			case <-p.jobs:
				read()
			}
		}
	}()
	return p, nil
}
func (p *skillsPane) State() api.SideState { st := p.state; return &st }
func (p *skillsPane) Act(action string, _ map[string]string) error {
	switch action {
	case "toggle":
		p.state.Notice = "Claude Code has no verified skill on/off control. Enabled and observed use are unavailable."
		return nil
	case "refresh":
		select {
		case p.jobs <- action:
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
		st.Notice = err.Error()
		return st
	}
	st.Global, st.Project = global, skills.ProjectDir(ctx.Folder)
	project := skills.ProjectDir(files.OSPath(ctx.Folder, ctx.Distro))
	rows, err := skills.Rows(global, project)
	if err != nil {
		st.Notice = err.Error()
		return st
	}
	connection := ""
	if ctx.ConnectionID != "" {
		c, e := clauderuntime.LoadConnection(ctx.ConnectionRoot, ctx.ConnectionID)
		if e != nil {
			st.Notice = e.Error()
		} else {
			profile, e := clauderuntime.ProfileFor(ctx.ConnectionRoot, c)
			if e != nil {
				st.Notice = e.Error()
			} else if profile.Distro != "" {
				st.Connection = clauderuntime.SkillDir(profile) + " (unavailable from this host)"
			} else {
				connection = clauderuntime.SkillDir(profile)
				st.Connection = connection
			}
		}
	}
	var runtime []clauderuntime.Skill
	if ctx.ConnectionID != "" {
		runtime, err = clauderuntime.Skills(connection, project)
	}
	if err != nil {
		st.Notice = err.Error()
	}
	for _, row := range rows {
		var sources []string
		if row.InGlobal {
			sources = append(sources, global)
		}
		if row.InProject {
			sources = append(sources, project)
		}
		state := skillState(row.Name, sources, runtime)
		st.Rows = append(st.Rows, api.SkillRow{Name: row.Name, Copy: string(row.Status), State: state, Reason: row.Reason})
	}
	return st
}

func skillState(name string, sources []string, runtime []clauderuntime.Skill) string {
	state := ""
	for _, source := range sources {
		found := 0
		value := "unknown"
		for _, s := range runtime {
			if s.Name == name && filepath.Clean(s.Source) == filepath.Clean(source) {
				found++
				value = string(s.State.StateOrUnknown())
			}
		}
		if found != 1 {
			value = "unknown"
		}
		if state != "" && state != value {
			return "unknown"
		}
		state = value
	}
	if state == "" {
		return "unknown"
	}
	return state
}
