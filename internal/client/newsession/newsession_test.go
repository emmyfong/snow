package newsession

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/emmyfong/snow/internal/client/picker"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/internal/client/ui"
	"github.com/emmyfong/snow/pkg/api"
)

func TestNewSessionKeyboard(t *testing.T) {
	m := New("/work/api")
	for range 2 {
		if got := advanceTab(m); got != picker.Open {
			t.Fatalf("Tab returned %v, want open", got)
		}
	}
	if got := m.Key(tea.Key{Code: tea.KeyDown}); got != picker.Open {
		t.Fatalf("Down returned %v, want open", got)
	}
	if got := m.Choice(); got.Layout != api.LayoutPresets[0].Name {
		t.Fatalf("layout = %q, want %q", got.Layout, api.LayoutPresets[0].Name)
	}
	advanceTab(m)
	if got := m.Key(tea.Key{Code: 'x', Text: "x"}); got != picker.Open {
		t.Fatalf("typing returned %v, want open", got)
	}
	if got := m.Choice().Folder; got != "/work/apix" {
		t.Fatalf("folder = %q, want %q", got, "/work/apix")
	}
	if got := m.Key(tea.Key{Code: tea.KeyEnter}); got != picker.Accepted {
		t.Fatalf("Enter returned %v, want accepted", got)
	}
	if got := New("/work").Key(tea.Key{Code: tea.KeyEscape}); got != picker.Cancelled {
		t.Fatalf("Esc returned %v, want cancelled", got)
	}
}

func TestNewSessionMouseParity(t *testing.T) {
	byKey := New("/work/api")
	advanceTab(byKey)
	advanceTab(byKey)
	byKey.Key(tea.Key{Code: tea.KeyDown})

	byMouse := New("/work/api")
	box, x, y := byMouse.View(theme.Default(), 80, 24)
	plain := ansi.Strip(box)
	row := strings.Index(plain, api.LayoutPresets[0].Name)
	if row < 0 {
		t.Fatalf("no layout row in dialog:\n%s", plain)
	}
	rowY := strings.Count(plain[:row], "\n")
	lines := strings.Split(plain, "\n")
	rowX := ansi.StringWidth(strings.Split(lines[rowY], api.LayoutPresets[0].Name)[0])
	if got := byMouse.Click(theme.Default(), 80, 24, x+rowX, y+rowY); got != picker.Open {
		t.Fatalf("layout click returned %v, want open", got)
	}
	if byMouse.Choice() != byKey.Choice() {
		t.Fatalf("mouse choice %+v differs from keyboard choice %+v", byMouse.Choice(), byKey.Choice())
	}
	if got := byMouse.Click(theme.Default(), 80, 24, 0, 0); got != picker.Cancelled {
		t.Fatalf("outside click returned %v, want cancelled", got)
	}
}

func TestNewSessionTitle(t *testing.T) {
	m := New("/work/api")
	box, _, _ := m.View(theme.Default(), 80, 24)
	if !strings.Contains(ansi.Strip(box), "New session") {
		t.Fatalf("dialog title missing:\n%s", ansi.Strip(box))
	}
}

func TestNewSessionHintsKeepEsc(t *testing.T) {
	for cols := 32; cols <= 80; cols++ {
		m := New("/work")
		box, _, _ := m.View(theme.Default(), cols, 24)
		if box == "" {
			t.Fatalf("dialog does not render at width %d", cols)
		}
		if got := ansi.Strip(box); !strings.Contains(got, "Esc cancel") {
			t.Fatalf("Esc cancel missing at width %d:\n%s", cols, got)
		}
	}
}

func TestNewSessionHintClicks(t *testing.T) {
	for _, tt := range []struct {
		key  string
		want picker.Result
	}{
		{key: "Enter", want: picker.Accepted},
		{key: "Esc", want: picker.Cancelled},
		{key: "Tab", want: picker.Open},
	} {
		t.Run(tt.key, func(t *testing.T) {
			m := New("/work")
			box, left, top := m.View(theme.Default(), 80, 24)
			width, _ := ui.Size(box)
			hints := m.hints()
			var span *ui.HintSpan
			for _, candidate := range ui.HintSpans(hints, width-2) {
				if hints[candidate.Index].Key == tt.key {
					spanCopy := candidate
					span = &spanCopy
					break
				}
			}
			if span == nil {
				t.Fatalf("%s hint is not visible:\n%s", tt.key, ansi.Strip(box))
			}
			got := m.Click(theme.Default(), 80, 24, left+1+span.X, top+1+m.hintsRow())
			if got != tt.want {
				t.Fatalf("clicking %s returned %v, want %v", tt.key, got, tt.want)
			}
			if tt.key == "Tab" {
				if req := m.NextFolderCompletionRequest(); req == nil || req.Text != "/work" {
					t.Fatalf("Tab hint did not complete the folder: %+v", req)
				}
			}
		})
	}
}

func TestFolderTabCompletes(t *testing.T) {
	for _, tt := range []struct {
		name          string
		folder        string
		matches       []string
		wantFolder    string
		nativePath    bool
		wantRequest   bool
		wantMovedNext bool
	}{
		{name: "empty moves on", folder: "", wantMovedNext: true},
		{name: "trailing slash moves on", folder: "/work/", wantMovedNext: true},
		{name: "trailing backslash moves on", folder: `C:\work\`, wantMovedNext: true},
		{name: "no match moves on", folder: "/work/z", wantRequest: true, wantMovedNext: true},
		{name: "one match adds separator", folder: "/work/al", matches: []string{"alpha"}, wantRequest: true, wantFolder: "/work/alpha/", nativePath: true},
		{name: "common prefix extends", folder: "/work/al", matches: []string{"alpha", "alpine"}, wantRequest: true, wantFolder: "/work/alp", nativePath: true},
		{name: "multiple matches remain", folder: "/work/a", matches: []string{"a-b", "a_c"}, wantRequest: true, wantFolder: "/work/a"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := New(tt.folder)
			m.SetEnvironments([]api.Environment{{Label: "This machine", Profile: "host"}, {Label: "WSL Ubuntu", Profile: "Ubuntu", Distro: "Ubuntu"}}, 0)
			if got := m.Key(tea.Key{Code: tea.KeyTab}); got != picker.Open {
				t.Fatalf("Tab returned %v, want open", got)
			}
			request := m.NextFolderCompletionRequest()
			if (request != nil) != tt.wantRequest {
				t.Fatalf("folder request %+v, want request=%v", request, tt.wantRequest)
			}
			if request != nil {
				if request.Text != tt.folder || request.Profile != "host" || request.RequestID == "" {
					t.Fatalf("folder request %+v", request)
				}
				if !m.SetFolderCompletion(&api.FolderCompletion{RequestID: request.RequestID, Text: request.Text, Matches: tt.matches}) {
					t.Fatal("current folder completion was rejected")
				}
			}
			wantFolder := tt.wantFolder
			if tt.nativePath {
				wantFolder = filepath.FromSlash(wantFolder)
			}
			if tt.wantFolder != "" && m.Choice().Folder != wantFolder {
				t.Fatalf("folder %q, want %q", m.Choice().Folder, wantFolder)
			}
			if tt.name == "multiple matches remain" {
				before := m.Choice().Folder
				m.Key(tea.Key{Code: tea.KeyTab})
				if m.Choice().Folder != before {
					t.Fatalf("second Tab changed folder %q, want %q", m.Choice().Folder, before)
				}
				m.Paste("x")
				if m.Choice().Folder != before {
					t.Fatal("second Tab did not move to the next field")
				}
				return
			}
			before := m.Choice().Folder
			m.Paste("x")
			if tt.wantMovedNext && m.Choice().Folder != before {
				t.Fatalf("Tab left folder focused: %q", m.Choice().Folder)
			}
			if !tt.wantMovedNext && m.Choice().Folder == before {
				t.Fatal("completion moved focus away from the folder")
			}
		})
	}
}

func TestFolderCompletionUsesSelectedEnvironment(t *testing.T) {
	m := New("/home/u/al")
	m.SetEnvironments([]api.Environment{{Label: "This machine", Profile: "host"}, {Label: "WSL Ubuntu", Profile: "Ubuntu", Distro: "Ubuntu"}}, 1)
	m.Key(tea.Key{Code: tea.KeyTab})
	request := m.NextFolderCompletionRequest()
	if request == nil || request.Profile != "Ubuntu" {
		t.Fatalf("folder request %+v, want WSL profile Ubuntu", request)
	}
	if !m.SetFolderCompletion(&api.FolderCompletion{RequestID: request.RequestID, Text: request.Text, Matches: []string{"alpha"}}) || m.Choice().Folder != "/home/u/alpha/" {
		t.Fatalf("WSL completion folder %q", m.Choice().Folder)
	}
}

func TestFolderCompletionStaleAnswer(t *testing.T) {
	m := New("/work/al")
	m.Key(tea.Key{Code: tea.KeyTab})
	request := m.NextFolderCompletionRequest()
	m.Key(tea.Key{Code: 'x', Text: "x"})
	if m.SetFolderCompletion(&api.FolderCompletion{RequestID: request.RequestID, Text: request.Text, Matches: []string{"alpha"}}) {
		t.Fatal("completion for edited text was accepted")
	}
	if got := m.Choice().Folder; got != "/work/alx" {
		t.Fatalf("stale response changed folder to %q", got)
	}
}

func TestFolderCompletionUnicodeCommonPrefixUsesRuneCount(t *testing.T) {
	m := New("/work/界")
	m.Key(tea.Key{Code: tea.KeyTab})
	request := m.NextFolderCompletionRequest()
	if !m.SetFolderCompletion(&api.FolderCompletion{RequestID: request.RequestID, Text: request.Text, Matches: []string{"界a", "界b"}}) {
		t.Fatal("current Unicode completion was rejected")
	}
	if got := m.Choice().Folder; got != "/work/界" {
		t.Fatalf("folder = %q, want unchanged Unicode prefix", got)
	}
	m.Key(tea.Key{Code: tea.KeyTab})
	m.Paste("x")
	if got := m.Choice().Folder; got != "/work/界" {
		t.Fatalf("second Tab with an exhausted Unicode prefix kept folder focus: %q", got)
	}
}

func TestFolderCompletionAfterEnvironmentChange(t *testing.T) {
	m := New("/work/al")
	environments := []api.Environment{{Label: "This machine", Profile: "host"}, {Label: "WSL Ubuntu", Profile: "Ubuntu", Distro: "Ubuntu"}}
	m.SetEnvironments(environments, 0)
	m.Key(tea.Key{Code: tea.KeyTab})
	request := m.NextFolderCompletionRequest()
	m.SetEnvironments(environments, 1)
	if m.SetFolderCompletion(&api.FolderCompletion{RequestID: request.RequestID, Text: request.Text, Matches: []string{"alpha"}}) {
		t.Fatal("completion for the previous environment was accepted")
	}
	if got := m.Choice().Folder; got != "/work/al" {
		t.Fatalf("environment change applied stale completion: %q", got)
	}
}

func TestFolderCompletionCacheClearedOnEnvironmentChange(t *testing.T) {
	m := New("/work/a")
	environments := []api.Environment{{Label: "This machine", Profile: "host"}, {Label: "WSL Ubuntu", Profile: "Ubuntu", Distro: "Ubuntu"}}
	m.SetEnvironments(environments, 0)
	m.Key(tea.Key{Code: tea.KeyTab})
	request := m.NextFolderCompletionRequest()
	if !m.SetFolderCompletion(&api.FolderCompletion{RequestID: request.RequestID, Text: request.Text, Matches: []string{"a-b", "a_c"}}) {
		t.Fatal("current folder completion was rejected")
	}
	m.SetEnvironments(environments, 1)
	m.Key(tea.Key{Code: tea.KeyTab})
	request = m.NextFolderCompletionRequest()
	if request == nil || request.Profile != "Ubuntu" {
		t.Fatalf("cached matches survived environment change: request %+v", request)
	}
}

func TestFolderCompletionFromClosedDialogCannotReachNewDialog(t *testing.T) {
	old := New("/work/al")
	old.Key(tea.Key{Code: tea.KeyTab})
	oldRequest := old.NextFolderCompletionRequest()
	current := New("/work/al")
	current.Key(tea.Key{Code: tea.KeyTab})
	currentRequest := current.NextFolderCompletionRequest()
	if oldRequest.RequestID == currentRequest.RequestID {
		t.Fatal("reopened dialog reused the closed dialog's request ID")
	}
	if current.SetFolderCompletion(&api.FolderCompletion{RequestID: oldRequest.RequestID, Text: oldRequest.Text, Matches: []string{"alpha"}}) {
		t.Fatal("completion from a closed dialog was accepted")
	}
	if !current.SetFolderCompletion(&api.FolderCompletion{RequestID: currentRequest.RequestID, Text: currentRequest.Text, Matches: []string{"alpine"}}) {
		t.Fatal("current dialog completion was rejected")
	}
}

func TestFolderShiftTabMovesBackWhileLookupIsPending(t *testing.T) {
	m := New("/work/al")
	m.Key(tea.Key{Code: tea.KeyTab})
	request := m.NextFolderCompletionRequest()
	m.Key(tea.Key{Code: tea.KeyTab, Mod: tea.ModShift})
	m.Paste("x")
	if got := m.Choice().Folder; got != "/work/al" {
		t.Fatalf("Shift+Tab left folder focused: %q", got)
	}
	if m.SetFolderCompletion(&api.FolderCompletion{RequestID: request.RequestID, Text: request.Text, Matches: []string{"alpha"}}) {
		t.Fatal("completion after Shift+Tab was accepted")
	}
}

func TestNewSessionMatchesGolden80x24(t *testing.T)  { newSessionMatchesGolden(t, 80, 24) }
func TestNewSessionMatchesGolden120x40(t *testing.T) { newSessionMatchesGolden(t, 120, 40) }

func newSessionMatchesGolden(t *testing.T, cols, rows int) {
	m := New("/work/al")
	m.SetEnvironments([]api.Environment{{Label: "This machine", Profile: "host"}, {Label: "WSL Ubuntu", Profile: "Ubuntu", Distro: "Ubuntu"}}, 1)
	m.Key(tea.Key{Code: tea.KeyTab})
	request := m.NextFolderCompletionRequest()
	if !m.SetFolderCompletion(&api.FolderCompletion{RequestID: request.RequestID, Text: request.Text, Matches: []string{"alpha", "alpine"}}) {
		t.Fatal("folder completion was rejected")
	}
	box, _, _ := m.View(theme.Default(), cols, rows)
	golden.RequireEqual(t, box)
}

func advanceTab(m *Model) picker.Result {
	result := m.Key(tea.Key{Code: tea.KeyTab})
	if request := m.NextFolderCompletionRequest(); request != nil {
		m.SetFolderCompletion(&api.FolderCompletion{RequestID: request.RequestID, Text: request.Text})
	}
	return result
}

func TestNewWindowTitle(t *testing.T) {
	m := ForWindow("/work/api")
	box, _, _ := m.View(theme.Default(), 80, 24)
	got := ansi.Strip(box)
	if !strings.Contains(got, "New window") || strings.Contains(got, "New session") {
		t.Fatalf("new-window dialog title incorrect:\n%s", got)
	}
}

func TestNewSessionNeverRendersPastBottomEdge(t *testing.T) {
	for _, runtimes := range [][]api.RuntimeConnection{
		nil,
		{{ID: "ready", Status: api.RuntimeStatusSignedIn, Ready: true}},
	} {
		m := New("/work")
		m.SetRuntimes(runtimes)
		var height int
		for rows := 14; rows < 24; rows++ {
			box, _, _ := m.View(theme.Default(), 80, rows)
			if box != "" {
				_, height = ui.Size(box)
				if height > rows {
					t.Fatalf("dialog height %d exceeds terminal height %d", height, rows)
				}
				if rows > 14 {
					short, _, _ := m.View(theme.Default(), 80, rows-1)
					if short != "" {
						_, shortHeight := ui.Size(short)
						if shortHeight > rows-1 {
							t.Fatalf("dialog height %d exceeds terminal height %d", shortHeight, rows-1)
						}
					}
				}
				break
			}
		}
		if height == 0 {
			t.Fatal("dialog did not fit at any tested height")
		}
	}
}

func TestNewSessionFolderPrefilled(t *testing.T) {
	m := New("/work/api")
	box, _, _ := m.View(theme.Default(), 80, 24)
	if !strings.Contains(ansi.Strip(box), "/work/api") {
		t.Fatalf("folder not shown:\n%s", ansi.Strip(box))
	}
	if got := m.Choice().Folder; got != "/work/api" {
		t.Fatalf("folder choice = %q, want %q", got, "/work/api")
	}
}

func TestNewSessionLayoutRows(t *testing.T) {
	m := New("")
	box, _, _ := m.View(theme.Default(), 80, 24)
	got := ansi.Strip(box)
	for i, preset := range api.LayoutPresets {
		if !strings.Contains(got, preset.Name) {
			t.Errorf("layout row %q missing:\n%s", preset.Name, got)
		}
		if i > 0 && strings.Index(got, preset.Name) < strings.Index(got, api.LayoutPresets[i-1].Name) {
			t.Errorf("layout rows are out of order:\n%s", got)
		}
	}
	if !strings.Contains(got, "No layout") || m.startItems()[0].Cols[0] != "Shell" {
		t.Fatalf("default rows missing:\n%s", got)
	}
}

func TestStartWithShowsClaudeWhenReady(t *testing.T) {
	m := New("/work")
	m.SetRuntimes([]api.RuntimeConnection{{ID: "conn", Status: api.RuntimeStatusSignedIn, Ready: true}})
	box, _, _ := m.View(theme.Default(), 80, 24)
	if got := ansi.Strip(box); !strings.Contains(got, "Claude Code") || m.startItems()[1].Cols[0] != "Claude Code" {
		t.Fatalf("ready Claude Code row missing:\n%s", got)
	}
	advanceTab(m)
	m.Key(tea.Key{Code: tea.KeyDown})
	if got := m.Choice(); got.Start != StartClaudeCode || got.Connection != "conn" {
		t.Fatalf("Claude Code choice = %+v", got)
	}
}

func TestReadyClaudeFitsMinimumDialogHeight(t *testing.T) {
	m := New("/work")
	m.SetSize(80, 15)
	m.SetRuntimes([]api.RuntimeConnection{{ID: "ready", Status: api.RuntimeStatusSignedIn, Ready: true}})
	box, _, _ := m.View(theme.Default(), 80, 15)
	if box == "" || strings.Contains(ansi.Strip(box), "Claude Code") {
		t.Fatalf("minimum-height dialog box empty=%v contains Claude=%v", box == "", strings.Contains(ansi.Strip(box), "Claude Code"))
	}
	m.SetSize(80, 16)
	box, _, _ = m.View(theme.Default(), 80, 16)
	if box == "" || !strings.Contains(ansi.Strip(box), "Claude Code") {
		t.Fatalf("one-row-taller dialog box empty=%v contains Claude=%v", box == "", strings.Contains(ansi.Strip(box), "Claude Code"))
	}
}

func TestStartWithHidesClaudeWhenNotReady(t *testing.T) {
	for _, list := range [][]api.RuntimeConnection{
		nil,
		{{ID: "conn", Status: api.RuntimeStatusUnknown, Ready: true}},
	} {
		m := New("/work")
		m.SetRuntimes(list)
		box, _, _ := m.View(theme.Default(), 80, 24)
		if got := ansi.Strip(box); len(m.startItems()) != 1 || !strings.Contains(got, "/login in a chat") {
			t.Fatalf("unready Claude Code row or sign-in line incorrect:\n%s", got)
		}
	}
}

func TestStartWithOnlyClaude(t *testing.T) {
	m := New("/work")
	m.SetRuntimes([]api.RuntimeConnection{{ID: "conn", Status: api.RuntimeStatusKeySaved, Ready: true}})
	box, _, _ := m.View(theme.Default(), 80, 24)
	got := ansi.Strip(box)
	if strings.Contains(got, "Codex") || strings.Contains(got, "OpenCode") {
		t.Fatalf("unsupported runtime shown:\n%s", got)
	}
}

func TestNewSessionClaudeGolden80x24(t *testing.T)  { newSessionClaudeGolden(t, 80, 24) }
func TestNewSessionClaudeGolden120x40(t *testing.T) { newSessionClaudeGolden(t, 120, 40) }

func newSessionClaudeGolden(t *testing.T, cols, rows int) {
	m := New("/work/api")
	m.SetRuntimes([]api.RuntimeConnection{{ID: "conn", Status: api.RuntimeStatusSignedIn, Ready: true}})
	box, _, _ := m.View(theme.Default(), cols, rows)
	golden.RequireEqual(t, box)
}

func TestNewSessionGolden80x24(t *testing.T)  { newSessionGolden(t, 80, 24) }
func TestNewSessionGolden120x40(t *testing.T) { newSessionGolden(t, 120, 40) }

func newSessionGolden(t *testing.T, cols, rows int) {
	m := New("/work/api")
	m.SetRuntimes(nil)
	box, _, _ := m.View(theme.Default(), cols, rows)
	golden.RequireEqual(t, box)
}

func TestFolderToLayoutHints(t *testing.T) {
	for name, open := range map[string]func(string) *Model{"session": New, "window": ForWindow} {
		t.Run(name, func(t *testing.T) {
			m := open("/work/pr")
			screen := func() string { box, _, _ := m.View(theme.Default(), 80, 24); return ansi.Strip(box) }
			if !strings.Contains(screen(), "Tab complete folder") || !strings.Contains(screen(), "terminal for commands") {
				t.Fatalf("missing folder or shell guidance:\n%s", screen())
			}
			m.Key(tea.Key{Code: tea.KeyTab})
			req := m.NextFolderCompletionRequest()
			if req == nil {
				t.Fatal("missing completion request")
			}
			m.SetFolderCompletion(&api.FolderCompletion{RequestID: req.RequestID, Text: req.Text, Matches: []string{"project"}})
			if !strings.Contains(screen(), "Tab next row") {
				t.Fatalf("completed path hint:\n%s", screen())
			}
			m.Key(tea.Key{Code: tea.KeyTab})
			m.Key(tea.Key{Code: tea.KeyTab})
			m.Key(tea.Key{Code: tea.KeyDown})
			if got := m.Choice(); got.Layout != "ide" || got.Folder != filepath.FromSlash("/work/project/") {
				t.Fatalf("selected %+v", got)
			}
		})
	}
}

func TestFolderToLayoutHintsGolden(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {120, 40}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			box, _, _ := New("/work/pr").View(theme.Default(), size[0], size[1])
			golden.RequireEqual(t, box)
		})
	}
}
