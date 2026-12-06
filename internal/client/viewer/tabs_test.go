package viewer

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/internal/client/ui"
	"github.com/emmyfong/snow/pkg/api"
)

func tabModel(width, height int) *Model {
	m := New(7, theme.Default())
	m.SetSize(width, height)
	st := states()["Ordinary"]
	st.Tabs = []api.ViewerTab{
		{Path: "pkg/parser.go"}, {Path: st.Path, Preview: true},
		{Path: "testdata/read.go"}, {Path: "guides/日本語.md"},
		{Path: "compatibility_notes_for_release.md"}, {Path: "cross_platform_viewer_review.txt"},
		{Path: "usage_reference_examples.md"},
	}
	st.Active = 1
	m.SetState(st)
	return m
}

func TestViewerTabRowGolden80x24(t *testing.T)  { viewerTabGolden(t, 80, 24) }
func TestViewerTabRowGolden120x40(t *testing.T) { viewerTabGolden(t, 120, 40) }

func viewerTabGolden(t *testing.T, width, height int) {
	t.Helper()
	m := tabModel(width, height)
	golden.RequireEqual(t, strings.Join(m.View(), "\n"))
}

func TestViewerTabKeys(t *testing.T) {
	m := tabModel(80, 24)
	for _, tt := range []struct {
		k      tea.Key
		action string
		index  int
	}{
		{key("["), api.ViewerActSelectTab, 0},
		{key("]"), api.ViewerActSelectTab, 2},
		{tea.Key{Code: 'w', Mod: tea.ModCtrl}, api.ViewerActCloseTab, 1},
	} {
		checkTabAction(t, m.Key(tt.k), tt.action, tt.index)
	}
}

func TestViewerTabClick(t *testing.T) {
	m := tabModel(80, 24)
	_, spans := m.tabRow()
	for _, span := range spans {
		action := api.ViewerActSelectTab
		if span.Kind == ui.TopBarTabClose {
			action = api.ViewerActCloseTab
		}
		checkTabAction(t, m.Click(span.X+span.W-1, 0), action, span.Index)
	}
	if m.Click(2, 1) != nil {
		t.Fatal("the path header was clickable as a tab")
	}
}

func TestViewerTabDoubleClickKeeps(t *testing.T) {
	m := tabModel(80, 24)
	now := time.Unix(10, 0)
	m.now = func() time.Time { return now }
	_, spans := m.tabRow()
	for _, span := range spans {
		if span.Kind == ui.TopBarTab && span.Index == m.st.Active {
			checkTabAction(t, m.Click(span.X+1, 0), api.ViewerActSelectTab, 1)
			now = now.Add(300 * time.Millisecond)
			checkTabAction(t, m.Click(span.X+1, 0), api.ViewerActKeepTab, 1)
			return
		}
	}
	t.Fatal("active preview title has no hit target")
}

func TestViewerTabPressKeepsItsTarget(t *testing.T) {
	m := tabModel(80, 24)
	_, spans := m.tabRow()
	for _, span := range spans {
		if span.Kind == ui.TopBarTabClose {
			click := m.CaptureClick(span.X, 0)
			st := m.st
			st.Tabs = append([]api.ViewerTab{{Path: "new.go"}}, st.Tabs...)
			st.Active = 0
			st.Path = st.Tabs[0].Path
			m.SetState(st)
			checkTabAction(t, click(), api.ViewerActCloseTab, 2)
			return
		}
	}
	t.Fatal("active tab has no close target")
}
func TestViewerTabFitsWithActiveAtEnd(t *testing.T) {
	m := tabModel(80, 24)
	m.st.Active = len(m.st.Tabs) - 1
	m.st.Path = m.st.Tabs[m.st.Active].Path
	for width := 1; width < 85; width++ {
		m.SetSize(width, 24)
		row, spans := m.tabRow()
		if ansi.StringWidth(row) != width {
			t.Fatalf("width %d drew %d cells", width, ansi.StringWidth(row))
		}
		found := false
		for _, span := range spans {
			if span.Kind == ui.TopBarTabClose && span.Index == m.st.Active {
				found = true
			}
		}
		if !found {
			t.Fatalf("width %d hid the close control for the shown tab", width)
		}
	}
}

func checkTabAction(t *testing.T, msg api.Message, action string, index int) {
	t.Helper()
	a, ok := msg.(*api.SidePaneAction)
	if !ok || a.Pane != 7 || a.Action != action || a.Args[api.ArgViewerTab] != fmt.Sprint(index) {
		t.Fatalf("action %+v, want %s for tab %d", msg, action, index)
	}
}
