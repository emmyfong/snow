package viewer

import (
	"path"
	"strconv"

	"github.com/emmyfong/snow/internal/client/ui"
	"github.com/emmyfong/snow/pkg/api"
)

func (m *Model) tabRow() (string, []ui.TopBarSpan) {
	names := make(map[string]int, len(m.st.Tabs))
	for _, tab := range m.st.Tabs {
		names[path.Base(tab.Path)]++
	}
	tabs := make([]ui.FileTab, 0, len(m.st.Tabs))
	for _, tab := range m.st.Tabs {
		name := path.Base(tab.Path)
		if names[name] > 1 {
			name = tab.Path
		}
		tabs = append(tabs, ui.FileTab{Title: name, Preview: tab.Preview})
	}
	return ui.FileTabsRow(m.th, ui.FileTabsOptions{Width: m.width, Active: m.st.Active, Tabs: tabs})
}

func (m *Model) tabAction(action string, index int) api.Message {
	if index < 0 || index >= len(m.st.Tabs) {
		return nil
	}
	return &api.SidePaneAction{Pane: m.id, Action: action, Args: map[string]string{
		api.ArgViewerTab: strconv.Itoa(index), api.ArgPath: m.st.Tabs[index].Path,
	}}
}

func (m *Model) nextTab(step int) api.Message {
	n := len(m.st.Tabs)
	if n < 2 {
		return nil
	}
	return m.tabAction(api.ViewerActSelectTab, (m.st.Active+step+n)%n)
}

// Click selects a viewer tab or uses its close target.
func (m *Model) Click(x, y int) api.Message {
	if y != 0 || len(m.st.Tabs) == 0 || m.height <= 0 {
		return nil
	}
	_, spans := m.tabRow()
	for _, span := range spans {
		if x < span.X || x >= span.X+span.W {
			continue
		}
		if span.Kind == ui.TopBarTabClose {
			return m.tabAction(api.ViewerActCloseTab, span.Index)
		}
		return m.tabAction(api.ViewerActSelectTab, span.Index)
	}
	return nil
}
