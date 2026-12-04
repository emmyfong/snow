package home

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/golden"
)

func TestPasteFocusedInput(t *testing.T) {
	for name, lineBreak := range map[string]string{"CR": "\r", "CRLF": "\r\n", "LF": "\n"} {
		t.Run(name, func(t *testing.T) {
			m := screen(80, 24, session("api", time.Minute, 1))
			m.Update(press(tea.KeyDown))
			if cmd := m.Update(tea.PasteMsg{Content: "paste" + lineBreak + "界 name"}); cmd != nil {
				t.Fatal("paste submitted input")
			}
			if m.input != "paste 界 name" || m.selected != -1 {
				t.Fatalf("input %q, selected %d", m.input, m.selected)
			}
			m.input = ""
			m.Update(tea.PasteMsg{Content: "/hel"})
			if ms := m.matches(); !m.commanding() || len(ms) != 1 || ms[0].Name != "help" {
				t.Fatalf("paste did not filter commands: %#v", ms)
			}
		})
	}
}

func TestPasteRoutesToHomeModal(t *testing.T) {
	for _, mode := range []string{"dialog", "rename", "confirm", "help", "theme"} {
		t.Run(mode, func(t *testing.T) {
			m := screen(80, 24, session("api", time.Minute, 1))
			switch mode {
			case "dialog":
				m.SetFolder("/work/")
				m.openNewSession()
			case "rename":
				m.startNaming("api")
			case "confirm":
				m.askLeave()
			case "help":
				m.help = true
			case "theme":
				m.cmdTheme("")
			}
			if cmd := m.Update(tea.PasteMsg{Content: "one\r\ntwo\rthree\nfour"}); cmd != nil {
				t.Fatal("paste submitted modal")
			}
			if m.input != "" {
				t.Fatalf("paste leaked into home input: %q", m.input)
			}
			switch mode {
			case "dialog":
				if got := m.dialog.Choice().Folder; got != "/work/one two three four" {
					t.Fatalf("folder %q", got)
				}
			case "rename":
				if got := m.naming.name; got != "apione two three four" {
					t.Fatalf("name %q", got)
				}
			}
		})
	}
}

func TestHomePasteGolden(t *testing.T) {
	for _, mode := range []string{"name", "commands", "rename"} {
		for _, size := range [][2]int{{80, 24}, {120, 40}} {
			t.Run(fmt.Sprintf("%s%dx%d", mode, size[0], size[1]), func(t *testing.T) {
				sessionName := "api"
				if mode == "name" {
					sessionName = "pasted 界 session"
				}
				m := screen(size[0], size[1], session(sessionName, time.Minute, 1))
				text := "pasted\r\n界 session"
				switch mode {
				case "commands":
					text = "/hel"
				case "rename":
					m.startNaming("api")
				}
				m.Update(tea.PasteMsg{Content: text})
				golden.RequireEqual(t, m.View().Content)
			})
		}
	}
}

func TestHomePasteCommandSelection(t *testing.T) {
	m := screen(80, 24, session("api", time.Minute, 1))
	typeText(m, "/")
	m.Update(press(tea.KeyDown))
	m.Update(tea.PasteMsg{Content: "hel"})
	if m.cmdSel != 0 || !strings.Contains(m.View().Content, "/help") {
		t.Fatalf("selection %d, input %q", m.cmdSel, m.input)
	}
}
