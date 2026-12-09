package server

import (
	"github.com/emmyfong/snow/internal/store"
	"github.com/emmyfong/snow/pkg/api"
)

func (p *viewerPane) savedTabs() *store.ViewerTabs {
	if len(p.tabs) == 0 {
		return nil
	}
	tabs := make([]store.ViewerTab, len(p.tabs))
	for i, tab := range p.tabs {
		tabs[i] = store.ViewerTab{Path: tab.Path, Preview: tab.Preview}
	}
	return &store.ViewerTabs{Tabs: tabs, Active: p.active}
}

func (p *viewerPane) restoreTabs(saved *store.ViewerTabs) error {
	if saved == nil {
		return nil
	}
	tabs := make([]api.ViewerTab, 0, min(api.MaxViewerTabs, len(saved.Tabs)))
	seen := make(map[string]bool, cap(tabs))
	active, preview := 0, false
	for i, tab := range saved.Tabs {
		if !validTreePath(tab.Path) || len(tab.Path) > api.MaxViewerTabPath || seen[tab.Path] {
			continue
		}
		if i <= saved.Active {
			active = len(tabs)
		}
		tabs = append(tabs, api.ViewerTab{Path: tab.Path, Preview: tab.Preview && !preview})
		seen[tab.Path] = true
		preview = preview || tab.Preview
		if len(tabs) == api.MaxViewerTabs {
			break
		}
	}
	if len(tabs) == 0 {
		return nil
	}
	return p.showTab(tabs, active, 0)
}
