package server

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/emmyfong/snow/pkg/api"
)

// Act implements sidePane.
func (p *viewerPane) Act(action string, args map[string]string) error {
	if action == api.ViewerActRefresh {
		return p.start(p.current)
	}
	switch action {
	case api.ViewerActSelectTab, api.ViewerActCloseTab, api.ViewerActKeepTab:
	default:
		return fmt.Errorf("the viewer has no action %q", action)
	}
	tab, err := strconv.Atoi(args[api.ArgViewerTab])
	if err != nil || tab < 0 || tab >= len(p.tabs) {
		return fmt.Errorf("no viewer tab %q", args[api.ArgViewerTab])
	}
	if path := args[api.ArgPath]; path != "" && path != p.tabs[tab].Path {
		return fmt.Errorf("the viewer tab changed. Select it again")
	}
	switch action {
	case api.ViewerActCloseTab:
		path := p.tabs[tab].Path
		if err := p.closeTab(tab); err != nil {
			return err
		}
		delete(p.dirty, path)
		return nil
	case api.ViewerActKeepTab:
		p.tabs[tab].Preview = false
		return nil
	}
	if tab == p.active {
		return nil
	}
	return p.showTab(p.tabs, tab, 0)
}

// open shows path, at line, on the model goroutine.
func (p *viewerPane) open(path string, line int, preview bool) error {
	tabs := slices.Clone(p.tabs)
	index := slices.IndexFunc(tabs, func(tab api.ViewerTab) bool { return tab.Path == path })
	if index >= 0 {
		if !preview {
			tabs[index].Preview = false
		}
		return p.showTab(tabs, index, line)
	}
	tab := api.ViewerTab{Path: path, Preview: preview}
	if preview {
		index := slices.IndexFunc(tabs, func(tab api.ViewerTab) bool { return tab.Preview })
		if index >= 0 {
			tabs[index] = tab
			return p.showTab(tabs, index, line)
		}
	}
	if len(tabs) == api.MaxViewerTabs {
		oldest := -1
		for i, t := range tabs {
			if i != p.active && !t.Dirty {
				oldest = i
				break
			}
		}
		if oldest < 0 {
			return fmt.Errorf("all other viewer tabs have unsaved edits")
		}
		tabs = slices.Delete(tabs, oldest, oldest+1)
	}
	tabs = append(tabs, tab)
	return p.showTab(tabs, len(tabs)-1, line)
}

func (p *viewerPane) closeTab(index int) error {
	tabs := slices.Delete(slices.Clone(p.tabs), index, index+1)
	if index == p.active {
		return p.showTab(tabs, max(index-1, 0), 0)
	}
	if index < p.active {
		p.active--
	}
	p.tabs = tabs
	return nil
}

func (p *viewerPane) showTab(tabs []api.ViewerTab, index, line int) error {
	job := viewerJob{line: line, budget: viewerStateBudget - sizeViewer(&api.ViewerState{Tabs: tabs, Active: index})}
	if len(tabs) > 0 {
		job.path = tabs[index].Path
		if p.evidence != nil {
			job.evidence = p.evidence(job.path)
		}
	}
	if err := p.start(job); err != nil {
		return err
	}
	p.tabs, p.active = tabs, index
	if p.state.Path != job.path {
		p.state = api.ViewerState{Folder: p.state.Folder, Path: job.path, Loading: job.path != ""}
	}
	return nil
}
