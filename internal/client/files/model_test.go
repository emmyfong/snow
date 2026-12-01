package files

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/pkg/api"
)

// tree is the state the tests draw: a small project with git marks.
func tree() api.FilesState {
	return api.FilesState{
		Folder:   "/home/u/snow",
		Expanded: []string{"", "internal", "internal/server"},
		Folders: []api.FilesFolder{
			{Path: "", Entries: []api.FilesEntry{
				{Name: "internal", Path: "internal", Dir: true},
				{Name: "pkg", Path: "pkg", Dir: true},
				{Name: "README.md", Path: "README.md", Mark: "M"},
				{Name: "go.mod", Path: "go.mod"},
			}},
			{Path: "internal", Entries: []api.FilesEntry{
				{Name: "client", Path: "internal/client", Dir: true},
				{Name: "server", Path: "internal/server", Dir: true},
				{Name: "files", Path: "internal/files", Dir: true},
			}},
			{Path: "internal/server", Entries: []api.FilesEntry{
				{Name: "chat.go", Path: "internal/server/chat.go"},
				{Name: "files.go", Path: "internal/server/files.go", Mark: "A"},
				{Name: "gone.go", Path: "internal/server/gone.go", Mark: "D", Deleted: true},
			}},
		},
		Selected: "internal/server/files.go",
	}
}

func model(st api.FilesState, width, height int) *Model {
	m := New(7, theme.Default())
	m.SetSize(width, height)
	m.SetState(st)
	return m
}

func key(text string) tea.Key {
	switch text {
	case "enter":
		return tea.Key{Code: tea.KeyEnter}
	case "up":
		return tea.Key{Code: tea.KeyUp}
	case "down":
		return tea.Key{Code: tea.KeyDown}
	case "right":
		return tea.Key{Code: tea.KeyRight}
	case "left":
		return tea.Key{Code: tea.KeyLeft}
	}
	return tea.Key{Text: text}
}

// TestFilesEnterOpensFile: Enter on a file asks the server to open it.
func TestFilesEnterOpensFile(t *testing.T) {
	m := model(tree(), 80, 24)
	cmd, ok := m.Key(key("enter")).(*api.Command)
	if !ok || cmd.Op != api.OpOpenFile || cmd.Target != 7 || cmd.Args[api.ArgPath] != "internal/server/files.go" {
		t.Fatalf("Enter sent %+v, want open-file for the selected file", cmd)
	}
}

// TestFilesEnterTogglesFolder: Enter on a folder opens it, and Enter again
// closes it.
func TestFilesEnterTogglesFolder(t *testing.T) {
	closed := tree()
	closed.Expanded = []string{""}
	m := model(closed, 80, 24)
	m.move(m.index("internal"))
	a, ok := m.Key(key("enter")).(*api.SidePaneAction)
	if !ok || a.Action != api.FilesActExpand || a.Args[api.ArgPath] != "internal" {
		t.Fatalf("Enter on a closed folder sent %+v, want expand", a)
	}
	st := tree()
	st.Expanded = []string{"", "internal"}
	m.SetState(st)
	m.move(m.index("internal"))
	a, ok = m.Key(key("enter")).(*api.SidePaneAction)
	if !ok || a.Action != api.FilesActCollapse {
		t.Fatalf("Enter on an open folder sent %+v, want collapse", a)
	}
}

// TestFilesLeftGoesToParent: Left on a file selects the folder that holds
// it.
func TestFilesLeftGoesToParent(t *testing.T) {
	m := model(tree(), 80, 24)
	m.Key(key("left"))
	if m.sel != "internal/server" {
		t.Fatalf("selection %q after Left, want internal/server", m.sel)
	}
	a, ok := m.Key(key("left")).(*api.SidePaneAction)
	if !ok || a.Action != api.FilesActCollapse || a.Args[api.ArgPath] != "internal/server" {
		t.Fatalf("Left on an open folder sent %+v, want collapse", a)
	}
	st := tree()
	st.Expanded = []string{"", "internal"}
	m.SetState(st)
	m.move(m.index("internal/server"))
	m.Key(key("left"))
	if m.sel != "internal" {
		t.Fatalf("selection %q after Left on a closed folder, want internal", m.sel)
	}
}

// TestFilesCollapsedFolderHidesChildren: a folder not in Expanded has no
// rows of its own.
func TestFilesCollapsedFolderHidesChildren(t *testing.T) {
	st := tree()
	st.Expanded = []string{""}
	m := model(st, 80, 24)
	for _, r := range m.rows() {
		if strings.HasPrefix(r.entry.Path, "internal/") {
			t.Fatalf("row %q is visible below a closed folder", r.entry.Path)
		}
	}
}

// TestFilesServerSelectionReveals: a Selected path from the server moves
// the selection once, and later local moves stay.
func TestFilesServerSelectionReveals(t *testing.T) {
	m := model(tree(), 80, 24)
	m.move(m.index("README.md"))
	st := tree()
	st.Selected = "internal/server/chat.go"
	m.SetState(st)
	if m.sel != "internal/server/chat.go" {
		t.Fatalf("selection %q, want the server's reveal", m.sel)
	}
	m.move(m.index("README.md"))
	m.SetState(st) // the same reveal must not move it again
	if m.sel != "README.md" {
		t.Fatalf("selection %q after moving, want README.md", m.sel)
	}
}

// TestFilesClickSelectsThenOpens: one click selects, the next opens.
func TestFilesClickSelectsThenOpens(t *testing.T) {
	m := model(tree(), 80, 24)
	m.move(m.index("internal"))
	row := -1
	for i, r := range m.rows() {
		if r.entry.Path == "internal/server/files.go" {
			row = i
		}
	}
	if row < 0 {
		t.Fatal("the file has no row")
	}
	y := row - m.top + 1
	if got := m.Click(0, y); got != nil {
		t.Fatalf("first click sent %+v, want selection only", got)
	}
	cmd, ok := m.Click(0, y).(*api.Command)
	if !ok || cmd.Args[api.ArgPath] != "internal/server/files.go" {
		t.Fatalf("second click sent %+v, want open-file", cmd)
	}
}

func overflowingTree() api.FilesState {
	entries := make([]api.FilesEntry, api.MaxFilesEntries)
	for i := range entries {
		name := fmt.Sprintf("f%04d.txt", i+1)
		entries[i] = api.FilesEntry{Name: name, Path: "many/" + name}
	}
	return api.FilesState{
		Folder:   "/home/u/snow",
		Expanded: []string{"", "many"},
		Folders: []api.FilesFolder{
			{Entries: []api.FilesEntry{{Name: "many", Path: "many", Dir: true}}},
			{Path: "many", Entries: entries},
		},
		Omitted: 100,
	}
}

func TestFilesOmittedFooter(t *testing.T) {
	const height = 24
	const footer = "100 more entries not shown"
	st := overflowingTree()
	m := model(st, 80, height)
	footerY := height - 2
	if got := ansi.Strip(m.View()[footerY]); !strings.Contains(got, footer) {
		t.Fatalf("footer row = %q, want %q", got, footer)
	}
	if cmd := m.Click(0, footerY); cmd != nil || m.sel != "many" {
		t.Fatalf("click on footer sent %v and selected %q", cmd, m.sel)
	}

	m.Key(tea.Key{Code: tea.KeyEnd})
	last := st.Folders[1].Entries[api.MaxFilesEntries-1]
	view := m.View()
	if got := ansi.Strip(view[footerY-1]); !strings.Contains(got, last.Name) {
		t.Fatalf("last tree row = %q, want %q", got, last.Name)
	}
	if got := ansi.Strip(view[footerY]); !strings.Contains(got, footer) {
		t.Fatalf("footer row after End = %q, want %q", got, footer)
	}
	cmd, ok := m.Click(0, footerY-1).(*api.Command)
	if !ok || cmd.Op != api.OpOpenFile || cmd.Args[api.ArgPath] != last.Path {
		t.Fatalf("click on selected last file sent %+v, want open-file for %q", cmd, last.Path)
	}

	st.Omitted = 0
	m.SetState(st)
	if got := ansi.Strip(strings.Join(m.View(), "\n")); strings.Contains(got, footer) {
		t.Fatal("footer is still visible after the omitted count cleared")
	}
}

func TestFilesOmittedFooterLeavesTreeRow(t *testing.T) {
	st := tree()
	st.Omitted = 1
	st.Error = "read failed"
	m := model(st, 80, 5)
	view := m.View()
	if got := ansi.Strip(view[2]); !strings.Contains(got, "1 more entry not shown") {
		t.Fatalf("footer row = %q, want omitted count above the error", got)
	}
	if got := ansi.Strip(view[3]); !strings.Contains(got, st.Error) {
		t.Fatalf("error row = %q, want %q", got, st.Error)
	}
	m.SetSize(80, 4)
	view = m.View()
	if got := ansi.Strip(view[1]); !strings.Contains(got, "files.go") {
		t.Fatalf("only tree row = %q, want selected file", got)
	}
	if got := ansi.Strip(view[2]); !strings.Contains(got, st.Error) {
		t.Fatalf("error row = %q, want %q", got, st.Error)
	}
}

func TestFilesOmittedFooterEmptyTree(t *testing.T) {
	for _, tc := range []struct {
		name    string
		omitted int
		err     string
		height  int
		want    string
	}{
		{name: "empty tree", omitted: 3, height: 24, want: "3 more entries not shown"},
		{name: "header and hints", omitted: 1, height: 2},
		{name: "one body row", omitted: 1, height: 3},
		{name: "space for footer", omitted: 1, height: 5, want: "1 more entry not shown"},
		{name: "space for footer and error", omitted: 1, err: "read failed", height: 5, want: "1 more entry not shown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := model(api.FilesState{Omitted: tc.omitted, Error: tc.err}, 80, tc.height)
			view := ansi.Strip(strings.Join(m.View(), "\n"))
			if tc.want == "" {
				if strings.Contains(view, "not shown") {
					t.Fatalf("footer takes a row in a pane of height %d", tc.height)
				}
			} else if !strings.Contains(view, tc.want) {
				t.Fatalf("view %q is missing %q", view, tc.want)
			}
			if strings.Contains(view, "This folder has no files.") {
				t.Fatalf("view claims the folder has no files with %d omitted", tc.omitted)
			}
		})
	}
}

func TestFilesOmittedFooterPaging(t *testing.T) {
	m := model(overflowingTree(), 80, 6)
	for _, step := range []struct {
		key  rune
		want string
	}{
		{key: tea.KeyPgDown, want: "many/f0002.txt"},
		{key: tea.KeyPgUp, want: "many"},
	} {
		m.Key(tea.Key{Code: step.key})
		if m.sel != step.want {
			t.Fatalf("page key selected %q, want %q", m.sel, step.want)
		}
		if got := ansi.Strip(m.View()[4]); !strings.Contains(got, "100 more entries not shown") {
			t.Fatalf("footer after page key = %q", got)
		}
	}
}

func TestFilesOmittedFooterGolden(t *testing.T) {
	st := overflowingTree()
	for _, th := range theme.Builtin() {
		for _, size := range [][2]int{{80, 24}, {120, 40}} {
			t.Run(fmt.Sprintf("%s_%dx%d", th.Name, size[0], size[1]), func(t *testing.T) {
				m := New(7, th)
				m.SetSize(size[0], size[1])
				m.SetState(st)
				m.Key(tea.Key{Code: tea.KeyEnd})
				golden.RequireEqual(t, strings.Join(m.View(), "\n"))
			})
		}
	}
}

// TestFilesPaneGolden draws the tree at both sizes in every builtin theme.
func TestFilesPaneGolden(t *testing.T) {
	for _, th := range theme.Builtin() {
		for _, size := range [][2]int{{80, 24}, {120, 40}} {
			t.Run(fmt.Sprintf("%s_%dx%d", th.Name, size[0], size[1]), func(t *testing.T) {
				m := New(7, th)
				m.SetSize(size[0], size[1])
				m.SetState(tree())
				golden.RequireEqual(t, strings.Join(m.View(), "\n"))
			})
		}
	}
}

// TestFilesHintsListWorkingKeys shows only actions the pane handles.
func TestFilesHintsListWorkingKeys(t *testing.T) {
	got := ansi.Strip(strings.Join(model(tree(), 80, 24).View(), "\n"))
	if !strings.Contains(got, "Enter view") {
		t.Fatalf("files pane hints %q, want Enter view", got)
	}
	for _, hint := range []string{"edit", "add to chat"} {
		if strings.Contains(got, hint) {
			t.Fatalf("files pane hints %q, unexpectedly includes %q", got, hint)
		}
	}
}

func TestFilesLongNameCutMark(t *testing.T) {
	for _, tc := range []struct {
		label      string
		name       string
		mark       string
		unselected bool
		width      int
		want       string
	}{
		{label: "no git mark", name: "abcdefghij.txt", width: 10, want: "  abcdefg…"},
		{label: "git mark", name: "abcdefghij.txt", mark: "?", width: 10, want: "  abcde… ?"},
		{label: "unselected with git mark", name: "abcdefghij.txt", mark: "?", unselected: true, width: 10, want: "  abcde… ?"},
		{label: "exact fit", name: "abcdef", mark: "?", width: 9, want: "  abcdef?"},
		{label: "wide characters", name: "界界界.txt", width: 8, want: "  界界… "},
		{label: "wide characters with git mark", name: "界界界.txt", mark: "M", width: 9, want: "  界界… M"},
		{label: "one cell for cut mark", name: "long.txt", width: 1, want: "…"},
		{label: "one cell for git mark", name: "long.txt", mark: "?", width: 1, want: "?"},
		{label: "two cells", name: "long.txt", mark: "?", width: 2, want: "…?"},
		{label: "three cells", name: "long.txt", mark: "?", width: 3, want: "… ?"},
	} {
		t.Run(tc.label, func(t *testing.T) {
			entries := []api.FilesEntry{{Name: tc.name, Path: tc.name, Mark: tc.mark}}
			y := 1
			if tc.unselected {
				entries = append([]api.FilesEntry{{Name: "first", Path: "first"}}, entries...)
				y++
			}
			st := api.FilesState{Folders: []api.FilesFolder{
				{Entries: entries},
			}}
			m := model(st, tc.width, 4)
			if got := ansi.Strip(m.View()[y]); got != tc.want {
				t.Errorf("file row = %q, want %q", got, tc.want)
			}
		})
	}
	t.Run("row width", func(t *testing.T) {
		m := New(7, theme.Default())
		name := strings.Repeat("界", 20) + ".txt"
		for width := 1; width <= 20; width++ {
			m.SetSize(width, 4)
			for _, mark := range []string{"", "?"} {
				line := m.rowLine(row{entry: api.FilesEntry{Name: name, Path: name, Mark: mark}})
				if got := ansi.StringWidth(line); got > width {
					t.Errorf("row with mark %q is %d cells at width %d", mark, got, width)
				}
			}
		}
	})
}

func TestFilesLongNameGolden(t *testing.T) {
	marked := strings.Repeat("long-name-", 15) + "notes.txt"
	unmarked := strings.Repeat("draft-", 14) + "notes.txt"
	st := api.FilesState{
		Folder: "/home/u/snow",
		Folders: []api.FilesFolder{
			{Entries: []api.FilesEntry{
				{Name: marked, Path: marked, Mark: "?"},
				{Name: unmarked, Path: unmarked},
			}},
		},
	}
	for _, th := range theme.Builtin() {
		for _, size := range [][2]int{{80, 24}, {120, 40}} {
			t.Run(fmt.Sprintf("%s_%dx%d", th.Name, size[0], size[1]), func(t *testing.T) {
				m := New(7, th)
				m.SetSize(size[0], size[1])
				m.SetState(st)
				golden.RequireEqual(t, strings.Join(m.View(), "\n"))
			})
		}
	}
}
