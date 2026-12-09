package server

import (
	"errors"
	"fmt"

	"github.com/emmyfong/snow/pkg/api"
)

func sidebarKind() sideKind {
	return sideKind{Name: api.PaneSidebar, Title: "Sidebar", Open: func(ctx sideContext) (sidePane, error) {
		return &sidebarPane{view: api.PaneFiles, files: openFiles(ctx), git: openGit(ctx)}, nil
	}}
}

type sidebarPane struct {
	view  string
	files *filesPane
	git   *gitPane
}

func (p *sidebarPane) State() api.SideState {
	st := &api.SidebarState{View: p.view}
	if p.view == api.PaneGit {
		st.Git = p.git.stateForClient()
	} else {
		st.Files = p.files.stateForClient()
	}
	return st
}

func (p *sidebarPane) Act(action string, args map[string]string) error {
	if action == api.SidebarActView {
		switch view := args[api.ArgSidebarView]; view {
		case api.PaneFiles, api.PaneGit:
			p.view = view
			return nil
		default:
			return fmt.Errorf("unknown sidebar view %q", view)
		}
	}
	if p.view == api.PaneGit {
		return p.git.Act(action, args)
	}
	return p.files.Act(action, args)
}

func (p *sidebarPane) Close() error {
	p.files.cancel()
	p.git.cancel()
	return errors.Join(p.files.Close(), p.git.Close())
}

func shownGit(sp sidePane) *gitPane {
	switch p := sp.(type) {
	case *gitPane:
		return p
	case *sidebarPane:
		if p.view == api.PaneGit {
			return p.git
		}
	}
	return nil
}
