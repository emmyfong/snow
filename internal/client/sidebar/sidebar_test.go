package sidebar

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/pkg/api"
)

func TestSidebarSwitchKeys(t *testing.T) {
	m := New(5, theme.Default())
	for _, tt := range []struct {
		code rune
		view string
	}{{'2', api.PaneGit}, {'1', api.PaneFiles}} {
		msg, _ := m.Key(tea.Key{Code: tt.code, Text: string(tt.code)})
		wantView(t, msg, tt.view)
	}
}

func TestSidebarSwitchClick(t *testing.T) {
	m := New(5, theme.Default())
	for _, width := range []int{2, 3, 8, 10, 11, 12, 16, 24} {
		m.SetSize(width, 21)
		spans := m.switchSpans()
		if len(spans) != len(views) {
			t.Fatalf("width %d has %d view buttons, want both", width, len(spans))
		}
		row := ansi.Strip(m.View()[0])
		if ansi.StringWidth(row) != width {
			t.Fatalf("width %d has switch row %q", width, row)
		}
		for _, span := range spans {
			if !strings.Contains(row[span.X:span.X+span.W], choices[span.Index][:1]) {
				t.Fatalf("width %d hides button %s at %+v in %q", width, choices[span.Index], span, row)
			}
			msg, _ := m.Click(span.X, 0)
			wantView(t, msg, views[span.Index])
		}
	}
}

func TestSidebarCommitKeepsDigits(t *testing.T) {
	m := New(5, theme.Default())
	m.SetSize(40, 20)
	m.SetState(sample(api.PaneGit))
	m.Key(tea.Key{Code: 'c', Text: "c"})
	for _, r := range "Fix 12" {
		msg, _ := m.Key(tea.Key{Code: r, Text: string(r)})
		if msg != nil {
			t.Fatalf("typing %q sent %+v", r, msg)
		}
	}
	msg, _ := m.Key(tea.Key{Code: tea.KeyEnter})
	req, ok := msg.(*api.SidePaneAction)
	if !ok || req.Action != api.GitActCommit || req.Args[api.ArgGitMessage] != "Fix 12" {
		t.Fatalf("commit sent %+v", msg)
	}
}

func wantView(t *testing.T, msg api.Message, view string) {
	t.Helper()
	req, ok := msg.(*api.SidePaneAction)
	if !ok || req.Pane != 5 || req.Action != api.SidebarActView || req.Args[api.ArgSidebarView] != view {
		t.Fatalf("sent %+v, want %s view action", msg, view)
	}
}

func TestSidebarGolden80x24(t *testing.T)  { sidebarGolden(t, 80, 24) }
func TestSidebarGolden120x40(t *testing.T) { sidebarGolden(t, 120, 40) }

func sidebarGolden(t *testing.T, cols, rows int) {
	t.Helper()
	for _, view := range views {
		t.Run(view, func(t *testing.T) {
			m := New(5, theme.Default())
			m.SetSize(cols/5, rows-3)
			m.SetFocused(true)
			m.SetState(sample(view))
			screen := strings.Join(m.View(), "\n")
			if !strings.Contains(ansi.Strip(screen), "README.md") {
				t.Fatalf("filename hidden in the sidebar:\n%s", screen)
			}
			golden.RequireEqual(t, screen)
		})
	}
}

func sample(view string) api.SidebarState {
	st := api.SidebarState{View: view}
	if view == api.PaneGit {
		st.Git = &api.GitState{Folder: "/work", Branch: "main", Changes: []api.GitChange{
			{Path: "README.md", Index: "M"}, {Path: "main.go", Work: "?"},
		}}
	} else {
		st.Files = &api.FilesState{Folder: "/work", Expanded: []string{""}, Folders: []api.FilesFolder{
			{Entries: []api.FilesEntry{{Name: "cmd", Path: "cmd", Dir: true}, {Name: "README.md", Path: "README.md", Mark: "M"}}},
		}}
	}
	return st
}

func TestCompactControls(t *testing.T) {
	m := New(5, theme.Default())
	m.SetIDE(7, 9)
	m.SetAgents([]api.AgentInfo{{Pane: 9, State: api.AgentNeedsYou}})
	for _, width := range []int{16, 10, 8} {
		m.SetSize(width, 20)
		line := ansi.Strip(m.View()[1])
		if !strings.HasSuffix(line, "!") {
			t.Fatalf("no waiting mark at %d: %q", width, line)
		}
		for x, want := range map[int]int{0: 7, len(line) - 1: 9} {
			msg, _ := m.Click(x, 1)
			c, ok := msg.(*api.Command)
			if !ok || c.Op != api.OpToggleIDE || c.Target != want {
				t.Fatalf("click %d in %q: %+v", x, line, msg)
			}
		}
	}
}
