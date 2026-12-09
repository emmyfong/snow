package viewer

import (
	"fmt"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/emmyfong/snow/internal/client/ui"
	"github.com/emmyfong/snow/internal/editor"
	"github.com/emmyfong/snow/pkg/api"
)

type document struct {
	coloredText, coloredTheme string
	colored                   []string
	reportedDirty             bool
	saving, sent              string
	closeAfter                bool
	buffer                    *editor.Buffer
	request, hash, reason     string
	prompt, query, notice     string
	backwards                 bool
}

func (m *Model) pruneDocuments(tabs []api.ViewerTab) {
	open := map[string]bool{}
	for _, tab := range tabs {
		open[tab.Path] = true
	}
	for path := range m.documents {
		if !open[path] {
			delete(m.documents, path)
		}
	}
}

// LoadRequest starts one complete-text read for a newly shown tab.
func (m *Model) LoadRequest() *api.FileTextRequest {
	path := m.st.Path
	if path == "" || len(m.st.Tabs) == 0 || m.documents[path] != nil {
		return nil
	}
	d := &document{}
	m.documents[path] = d
	return m.requestText(path, d)
}

func (m *Model) requestText(path string, d *document) *api.FileTextRequest {
	m.sequence++
	id := strconv.FormatUint(m.sequence, 10)
	d.request = id
	return &api.FileTextRequest{Pane: m.id, Path: path, RequestID: id}
}

// AcceptText applies only the response to the tab's outstanding read.
func (m *Model) AcceptText(msg *api.FileText) {
	d := m.documents[msg.Path]
	if d == nil || d.request == "" || d.request != msg.RequestID {
		return
	}
	d.request = ""
	if d.buffer != nil && msg.ReadOnly != "" {
		d.notice = "Reload failed: " + msg.ReadOnly
		return
	}
	d.notice = ""
	d.hash = msg.Hash
	d.reason = msg.ReadOnly
	text := string(msg.Text)
	if d.reason != "" && msg.Path == m.st.Path {
		var lines []string
		for _, line := range m.st.Lines {
			if line.Number > 0 {
				lines = append(lines, line.Text)
			}
		}
		text = strings.Join(lines, "\n")
	}
	d.buffer = editor.New(text)
}

func (m *Model) editKey(k tea.Key) (api.Message, bool) {
	d := m.documents[m.st.Path]
	if d == nil || d.buffer == nil {
		return nil, false
	}
	if d.request != "" {
		return nil, true
	}
	key := k.String()
	if k.Mod == 0 && k.Text != "" {
		key = k.Text
	}
	if d.prompt != "" {
		switch key {
		case "esc":
			d.prompt = ""
		case "backspace":
			rs := []rune(d.prompt)
			d.prompt = string(rs[:len(rs)-1])
		case "enter":
			prompt := d.prompt
			d.prompt = ""
			if prompt[0] == ':' {
				return m.command(d, prompt[1:]), true
			}
			d.query = prompt[1:]
			d.backwards = prompt[0] == '?'
			d.search(d.backwards)
		default:
			d.prompt += k.Text
		}
		return nil, true
	}
	if d.buffer.Mode() != editor.Insert {
		switch key {
		case "r":
			if d.buffer.Dirty() || d.saving != "" {
				d.notice = "Unsaved edits. Use :e! to reload."
				return nil, true
			}
			delete(m.documents, m.st.Path)
			return m.LoadRequest(), true
		case "[", "]", "ctrl+w":
			return nil, false
		case "/", "?", ":":
			d.prompt = key
			return nil, true
		case "n", "N":
			d.search(d.backwards != (key == "N"))
			return nil, true
		}
	}
	if d.reason != "" {
		switch key {
		case "i", "I", "a", "A", "o", "O", "x", "d", "c", "p", "P", "u", "ctrl+r":
			d.notice = d.reason
			return nil, true
		}
	}
	wasDirty := d.buffer.Dirty()
	d.buffer.Key(key)
	if wasDirty != d.buffer.Dirty() {
		return m.DirtyUpdate(m.st.Path), true
	}
	return nil, true
}
func (d *document) search(backwards bool) {
	found, wrapped := d.buffer.Search(d.query, backwards)
	d.notice = ""
	if !found {
		d.notice = "Not found: " + d.query
	} else if wrapped {
		d.notice = "Search wrapped"
	}
}
func (m *Model) editView(d *document) []string {
	rows := make([]string, 0, m.height)
	if len(m.st.Tabs) > 0 {
		tabs, _ := m.tabRow()
		rows = append(rows, tabs)
	}
	rows = append(rows, m.header())
	text := d.buffer.Text()
	lines := strings.Split(text, "\n")
	if d.colored == nil || d.coloredText != text || d.coloredTheme != m.th.Name {
		d.colored = tokenLines(m.st.Path, ui.PlainText(strings.ReplaceAll(text, "\t", "    ")), m.th)
		d.coloredText, d.coloredTheme = text, m.th.Name
	}
	gutter := max(3, len(strconv.Itoa(len(lines)))) + 1
	row, col := d.buffer.Position()
	cursorX := ansi.StringWidth(strings.ReplaceAll(string([]rune(lines[row])[:col]), "\t", "    "))
	m.left = max(0, min(m.left, cursorX))
	if cursorX >= m.left+max(1, m.width-gutter) {
		m.left = cursorX - max(1, m.width-gutter) + 1
	}
	body := max(0, m.height-len(rows)-1)
	m.top = max(0, min(m.top, row))
	if row >= m.top+body {
		m.top = max(0, row-body+1)
	}
	lo, hi, visual := d.buffer.Selection()
	offset := 0
	for _, line := range lines[:min(len(lines), m.top)] {
		offset += len([]rune(line)) + 1
	}
	for i := m.top; i < len(lines) && len(rows) < m.height-1; i++ {
		runes := []rune(lines[i])
		line := ""
		if i < len(d.colored) {
			line = d.colored[i]
		}
		selectionStart, selectionEnd := 0, 0
		switch {
		case visual:
			selectionStart = max(0, lo-offset)
			selectionEnd = min(len(runes), hi-offset)
		case i == row && d.buffer.Mode() != editor.Insert:
			selectionStart = col
			selectionEnd = min(len(runes), col+1)
		}
		if selectionStart < selectionEnd {
			start := displayWidth(runes[:selectionStart])
			end := displayWidth(runes[:selectionEnd])
			selected := lipgloss.NewStyle().Foreground(m.th.SelectionFG).Background(m.th.Selection).Render(ui.PlainLine(strings.ReplaceAll(string(runes[selectionStart:selectionEnd]), "\t", "    ")))
			line = ansi.Cut(line, 0, start) + selected + ansi.Cut(line, end, ansi.StringWidth(line))
		} else if i == row && len(runes) == 0 && d.buffer.Mode() != editor.Insert {
			line = lipgloss.NewStyle().Background(m.th.Selection).Render(" ")
		}
		number := lipgloss.NewStyle().Foreground(m.th.Muted).Render(fmt.Sprintf("%*d ", gutter-1, i+1))
		rows = append(rows, ansi.Truncate(number+ansi.Cut(line, m.left, m.left+max(1, m.width-gutter)), m.width, ""))
		offset += len([]rune(lines[i])) + 1
	}
	for len(rows) < m.height-1 {
		rows = append(rows, "")
	}
	mark := ""
	if d.buffer.Dirty() {
		mark = " [+]"
	}
	status := fmt.Sprintf("%s  %s%s  %d,%d", d.buffer.Mode(), ui.PlainLine(m.st.Path), mark, row+1, col+1)
	if d.reason != "" {
		status += "  " + ui.PlainLine(d.reason)
	}
	if d.notice != "" {
		status += "  " + ui.PlainLine(d.notice)
	}
	if d.prompt != "" {
		status = ui.PlainLine(d.prompt)
	}
	rows = append(rows, ansi.Truncate(status, m.width, ""))
	return rows[:min(m.height, len(rows))]
}

func (m *Model) editCursor() (int, int, bool) {
	d := m.documents[m.st.Path]
	if d == nil || d.buffer == nil || d.buffer.Mode() != editor.Insert {
		return 0, 0, false
	}
	r, c := d.buffer.Position()
	lines := strings.Split(d.buffer.Text(), "\n")
	prefix := string([]rune(lines[r])[:c])
	x := ansi.StringWidth(strings.ReplaceAll(prefix, "\t", "    ")) - m.left + max(3, len(strconv.Itoa(len(lines)))) + 1
	y := m.headerHeight() + r - m.top
	return x, y, x >= 0 && x < m.width && y >= 0 && y < m.height-1
}

func displayWidth(rs []rune) int {
	return ansi.StringWidth(ui.PlainLine(strings.ReplaceAll(string(rs), "\t", "    ")))
}
