// Package newsession is the dialog that sets a new session's folder,
// starting program, and layout.
package newsession

import (
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/emmyfong/snow/internal/client/keys"
	"github.com/emmyfong/snow/internal/client/picker"
	"github.com/emmyfong/snow/internal/client/runtimepick"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/internal/client/ui"
	"github.com/emmyfong/snow/internal/pathmatch"
	"github.com/emmyfong/snow/pkg/api"
)

var folderRequestSeq atomic.Uint64

const (
	maxDialogWidth = 88
	minDialogWidth = 28

	// clipMark ends a row whose name is cut to fit the dialog.
	clipMark = "…"

	folderLabelRow = 0
	folderInputRow = 1
	startLabelRow  = 3
	startChoiceRow = 4
	layoutLabelRow = 6
	layoutFirstRow = 7
)

const (
	// StartShell selects a terminal pane for the new session.
	StartShell = "shell"
	// StartClaudeCode selects a ready Claude Code connection for the new session.
	StartClaudeCode = "claude-code"
)

type field int

const (
	folderField field = iota
	envField
	startField
	layoutField
)

func (m *Model) canCompleteFolder() bool {
	return m.focus == folderField && m.folder != "" && !strings.HasSuffix(m.folder, "/") &&
		!strings.HasSuffix(m.folder, `\`) && (m.folderMatchesText != m.folder || !m.folderMatchesExhausted)
}

func (m *Model) hints() []ui.Hint {
	tab := "next row"
	if m.canCompleteFolder() {
		tab = "complete folder"
	}
	hints := []ui.Hint{{Key: "Enter", Desc: "start"}, {Key: "Esc", Desc: "cancel"}, {Key: "Tab", Desc: tab}}
	if m.focus == folderField {
		hints = append(hints, ui.Hint{Key: "Shift+Tab", Desc: "layout"})
	}
	return hints
}

var layoutRows = func() []ui.ListItem {
	rows := []ui.ListItem{{Cols: []string{"No layout"}}}
	for _, preset := range api.LayoutPresets {
		rows = append(rows, ui.ListItem{Cols: []string{preset.Name, preset.Desc}})
	}
	return rows
}()

// Choice is the folder and layout selected for the new session. An empty
// layout means no preset.
type Choice struct {
	Folder     string
	Profile    string
	Start      string
	Connection string
	Layout     string
}

// Model is one open new-session dialog.
type Model struct {
	title                  string
	folder                 string
	start                  int
	layout                 int
	focus                  field
	runtimes               []api.RuntimeConnection
	runtimesKnown          bool
	cols                   int
	rows                   int
	envs                   []api.Environment
	envSel                 int
	environmentNotice      string
	folderPending          *api.FolderCompleteRequest
	folderPendingDistro    string
	folderRequestSent      bool
	folderMatches          []string
	folderMatchesText      string
	folderMatchesExhausted bool
}

// New opens the dialog with folder prefilled to create a session.
func New(folder string) *Model { return &Model{title: "New session", folder: folder} }

// ForWindow opens the dialog for a new window in the current session.
func ForWindow(folder string) *Model { return &Model{title: "New window", folder: folder} }

// Key handles a key press in the dialog.
func (m *Model) Key(k tea.Key) picker.Result {
	switch {
	case k.Code == tea.KeyEscape:
		return picker.Cancelled
	case k.Code == tea.KeyEnter:
		return picker.Accepted
	case k.Code == tea.KeyTab && k.Mod.Contains(tea.ModShift):
		m.clearFolderCompletion()
		m.moveField(-1)
		return picker.Open
	case k.Code == tea.KeyTab:
		if m.focus == folderField {
			if !m.canCompleteFolder() {
				m.clearFolderCompletion()
				m.moveField(1)
				return picker.Open
			}
			id := "new-session-folder-" + strconv.FormatUint(folderRequestSeq.Add(1), 10)
			environment := m.environment()
			m.folderPending = &api.FolderCompleteRequest{RequestID: id, Profile: environment.Profile, Text: m.folder}
			m.folderPendingDistro = environment.Distro
			m.folderRequestSent = false
			m.folderMatches = nil
			m.folderMatchesText = ""
			m.folderMatchesExhausted = false
			return picker.Open
		}
		m.moveField(1)
		return picker.Open
	case k.Code == tea.KeyUp || k.Code == tea.KeyDown:
		delta := 1
		if k.Code == tea.KeyUp {
			delta = -1
		}
		switch m.focus {
		case envField:
			m.selectEnvironment(picker.Move(m.envSel, delta, len(m.envs)))
		case startField:
			m.start = picker.Move(m.start, delta, len(m.startItems()))
		case layoutField:
			m.layout = picker.Move(m.layout, delta, len(layoutRows))
		}
		return picker.Open
	default:
		if m.focus == folderField {
			if folder, ok := keys.Edit(m.folder, k); ok {
				m.setFolder(folder)
			}
		}
		return picker.Open
	}
}

// Paste adds pasted text to the folder while that row is focused. Line
// breaks become spaces so the folder stays on one line.
func (m *Model) Paste(text string) {
	if m.focus == folderField {
		m.setFolder(m.folder + ui.PasteLine(text))
	}
}

// NextFolderCompletionRequest returns the next unsent folder lookup.
func (m *Model) NextFolderCompletionRequest() *api.FolderCompleteRequest {
	if m.folderPending == nil || m.folderRequestSent {
		return nil
	}
	m.folderRequestSent = true
	request := *m.folderPending
	return &request
}

// SetFolderCompletion applies a reply only while its request and folder text remain current.
func (m *Model) SetFolderCompletion(reply *api.FolderCompletion) bool {
	if reply == nil || m.folderPending == nil || m.focus != folderField || reply.RequestID != m.folderPending.RequestID || reply.Text != m.folderPending.Text || m.folder != reply.Text {
		return false
	}
	profile, text := m.environment(), m.folder
	if profile.Profile != m.folderPending.Profile || profile.Distro != m.folderPendingDistro {
		m.clearFolderCompletion()
		return false
	}
	m.folderPending, m.folderRequestSent = nil, false
	if reply.Err != "" || len(reply.Matches) == 0 {
		m.clearFolderCompletion()
		m.moveField(1)
		return true
	}
	sep := string(filepath.Separator)
	if profile.Distro != "" {
		sep = "/"
	}
	parent, leaf := splitFolder(text)
	if filepath.Separator == '\\' && profile.Distro == "" {
		parent = strings.ReplaceAll(parent, "/", `\`)
	}
	if len(reply.Matches) == 1 {
		m.setFolder(parent + reply.Matches[0] + sep)
		return true
	}
	common := pathmatch.CommonPrefix(reply.Matches, profile.Distro)
	commonRunes := len([]rune(common))
	leafRunes := len([]rune(leaf))
	if commonRunes > leafRunes {
		m.setFolder(parent + common)
	}
	m.folderMatches = append([]string(nil), reply.Matches...)
	m.folderMatchesText = m.folder
	m.folderMatchesExhausted = commonRunes <= leafRunes
	return true
}

func splitFolder(text string) (string, string) {
	i := strings.LastIndexAny(text, `/\\`)
	if i < 0 {
		return "", text
	}
	return text[:i+1], text[i+1:]
}

func (m *Model) setFolder(folder string) {
	if folder == m.folder {
		return
	}
	m.folder = folder
	m.clearFolderCompletion()
}

func (m *Model) clearFolderCompletion() {
	m.folderPending, m.folderMatches, m.folderMatchesText = nil, nil, ""
	m.folderPendingDistro = ""
	m.folderRequestSent = false
	m.folderMatchesExhausted = false
}

// Click handles a mouse click on a screen of cols by rows cells.
func (m *Model) Click(th theme.Theme, cols, rows, x, y int) picker.Result {
	m.SetSize(cols, rows)
	box, left, top := m.View(th, cols, rows)
	w, h := ui.Size(box)
	if box == "" || x < left || x >= left+w || y < top || y >= top+h {
		return picker.Cancelled
	}
	if x == left || x == left+w-1 || y == top || y == top+h-1 {
		return picker.Open
	}
	row := y - top - 1
	switch {
	case row == folderLabelRow || row == folderInputRow:
		m.focus = folderField
	case len(m.envs) > 1 && row >= 3 && row < m.startLabelRow()-1:
		m.focus = envField
		if selected := row - 4; selected >= 0 && selected < len(m.envs) {
			m.selectEnvironment(selected)
		}
	case row == m.startLabelRow():
		m.focus = startField
	case row >= m.startChoiceRow() && row < m.startChoiceRow()+len(m.startItems()):
		m.focus, m.start = startField, row-m.startChoiceRow()
	case row == m.layoutLabelRow():
		m.focus = layoutField
	case row >= m.layoutFirstRow() && row < m.layoutFirstRow()+len(layoutRows):
		m.focus, m.layout = layoutField, row-m.layoutFirstRow()
	case row == m.hintsRow():
		contentX := x - left - 1
		for _, span := range ui.HintSpans(m.hints(), w-2) {
			if contentX < span.X || contentX >= span.X+span.W {
				continue
			}
			switch span.Index {
			case 0:
				return picker.Accepted
			case 1:
				return picker.Cancelled
			case 2:
				return m.Key(tea.Key{Code: tea.KeyTab})
			case 3:
				return m.Key(tea.Key{Code: tea.KeyTab, Mod: tea.ModShift})
			}
		}
	}
	return picker.Open
}

func (m *Model) layoutFirstRow() int {
	return layoutFirstRow + m.startRows() - 1 + m.environmentRows()
}

func (m *Model) layoutLabelRow() int {
	return layoutLabelRow + m.startRows() - 1 + m.environmentRows()
}

func (m *Model) hintsRow() int {
	return m.layoutFirstRow() + len(layoutRows) + 1
}

// View draws the dialog centered on a screen of cols by rows cells.
func (m *Model) View(th theme.Theme, cols, rows int) (box string, x, y int) {
	sized := *m
	sized.SetSize(cols, rows)
	return sized.view(th, cols, rows)
}

func (m *Model) view(th theme.Theme, cols, rows int) (box string, x, y int) {
	w := min(maxDialogWidth, cols-4)
	if w < minDialogWidth || rows < 14 {
		return "", 0, 0
	}
	inner := w - 2
	body := []string{
		section(th, "Folder", m.focus == folderField),
		ui.Input(th, ui.InputOptions{Value: m.folder, Width: inner, Focused: m.focus == folderField}),
	}
	if m.environmentNotice != "" {
		body = append(body, lipgloss.NewStyle().Foreground(th.Muted).Render(m.environmentNotice))
	} else {
		matches := ""
		if m.folderMatchesText == m.folder && len(m.folderMatches) > 0 {
			matches = strings.Join(m.folderMatches, "  ")
			matches = ansi.Truncate(" "+matches, max(inner-1, 0), clipMark)
			matches = lipgloss.NewStyle().Foreground(th.Muted).Render(matches)
		}
		body = append(body, matches)
	}
	if len(m.envs) > 1 {
		body = append(body, section(th, "Environment", m.focus == envField), ui.List(th, ui.ListOptions{Items: m.environmentItems(), Selected: m.envSel, Width: inner, Clip: clipMark}), "")
	}
	body = append(body,
		section(th, "Start with", m.focus == startField),
		ui.List(th, ui.ListOptions{Items: m.startItems(), Selected: m.start, Width: inner, Clip: clipMark}),
	)
	if line := m.signInLine(); line != "" {
		body = append(body, lipgloss.NewStyle().Foreground(th.Muted).Render(line))
	}
	body = append(body,
		"",
		section(th, "Layout", m.focus == layoutField),
		ui.List(th, ui.ListOptions{Items: layoutRows, Selected: m.layout, Width: inner}),
		"",
		ui.KeyHints(th, m.hints(), inner),
	)
	box = ui.Panel(th, ui.PanelOptions{Title: m.title, Body: strings.Join(body, "\n"), Width: w})
	boxW, boxH := ui.Size(box)
	if boxW > cols || boxH > rows {
		return "", 0, 0
	}
	return box, max((cols-boxW)/2, 0), max((rows-boxH)/2, 0)
}

// Choice returns the folder and selected layout.
func (m *Model) Choice() Choice {
	choice := Choice{Folder: m.folder, Profile: m.environment().Profile, Start: StartShell}
	if m.start == 1 && len(m.startItems()) > 1 {
		choice.Start = StartClaudeCode
		for _, connection := range m.runtimes {
			if runtimepick.Ready(connection) {
				choice.Connection = connection.ID
				break
			}
		}
	}
	if m.layout > 0 && m.layout <= len(api.LayoutPresets) {
		choice.Layout = api.LayoutPresets[m.layout-1].Name
	}
	return choice
}

func section(th theme.Theme, text string, focused bool) string {
	color := th.Muted
	if focused {
		color = th.Accent
	}
	return lipgloss.NewStyle().Foreground(color).Render(text)
}
