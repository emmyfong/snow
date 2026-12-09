package viewer

import (
	"path"
	"slices"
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
		if tab.Dirty {
			name += "+"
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
	return m.CaptureClick(x, y)()
}

// CaptureClick remembers the file under the press while a server update
// can still rearrange the visible tab row before release.
func (m *Model) CaptureClick(x, y int) func() api.Message {
	if y == 0 && len(m.st.Tabs) != 0 && m.height > 0 {
		_, spans := m.tabRow()
		for _, span := range spans {
			if x >= span.X && x < span.X+span.W {
				path := m.st.Tabs[span.Index].Path
				return func() api.Message { return m.clickTab(path, span.Kind, x) }
			}
		}
	}
	return func() api.Message {
		m.clicks.Reset()
		return nil
	}
}

func (m *Model) clickTab(path, kind string, x int) api.Message {
	index := slices.IndexFunc(m.st.Tabs, func(tab api.ViewerTab) bool { return tab.Path == path })
	if index < 0 {
		m.clicks.Reset()
		return nil
	}
	closeTab := kind == ui.TopBarTabClose
	// Selection can move the close mark under a stationary double-click.
	if m.st.Tabs[index].Preview && (!closeTab || x == m.previewClickX) {
		m.previewClickX = x
		if m.clicks.Press(path, m.now()) {
			return m.tabAction(api.ViewerActKeepTab, index)
		}
	}
	if closeTab {
		m.clicks.Reset()
		return m.tabAction(api.ViewerActCloseTab, index)
	}
	if !m.st.Tabs[index].Preview {
		m.clicks.Reset()
	}
	return m.tabAction(api.ViewerActSelectTab, index)
}
