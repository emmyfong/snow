package session

import (
	tea "charm.land/bubbletea/v2"
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/emmyfong/snow/internal/config"
	"strings"
	"testing"
)

func TestPasteSessionPrompts(t *testing.T) {
	for _, mode := range []string{"window", "commands", "session", "themes"} {
		for name, lineBreak := range map[string]string{"CR": "\r", "CRLF": "\r\n", "LF": "\n"} {
			t.Run(mode+"/"+name, func(t *testing.T) {
				m, r := openPrompt(t, 80, 24)
				switch mode {
				case "window":
					m.closePrompt(false)
					m.startRename()
				case "session":
					typeIn(m, "rename\r")
					m.Update(press('u', tea.ModCtrl, ""))
				case "themes":
					typeIn(m, "theme\r")
				}
				if cmd := m.Update(tea.PasteMsg{Content: "one" + lineBreak + "界 two"}); cmd != nil {
					t.Fatal("paste submitted prompt")
				}
				if len(r.sent) != 0 {
					t.Fatalf("paste leaked to pane: %#v", r.sent)
				}
				if mode == "window" {
					if got := string(m.rename.text); got != "devone 界 two" {
						t.Fatalf("window name %q", got)
					}
				} else if got := m.prompt.input; got != "one 界 two" {
					t.Fatalf("prompt input %q", got)
				}
			})
		}
	}
}

func TestPasteCommandRefreshesMatches(t *testing.T) {
	m, _ := openPrompt(t, 80, 24)
	m.prompt.sel = 3
	m.prompt.notice = "old error"
	m.Update(tea.PasteMsg{Content: "hel"})
	ms := m.prompt.commandMatches()
	if len(ms) != 1 || ms[0].Name != "help" || m.prompt.sel != 0 || m.prompt.notice != "" {
		t.Fatalf("matches %#v, prompt %#v", ms, m.prompt)
	}
	typeIn(m, "\r")
	if m.over == nil {
		t.Fatal("explicit Enter did not open help")
	}
}

func TestPasteThemeRefreshesMatches(t *testing.T) {
	m, _ := openPrompt(t, 80, 24)
	typeIn(m, "theme\r")
	m.Update(tea.PasteMsg{Content: "nord"})
	if items := m.prompt.themePick.Items(); len(items) != 1 || !strings.Contains(ansi.Strip(items[0].Cols[0]), "Nord") {
		t.Fatalf("theme items %#v", items)
	}
	if m.theme.Name != "Nord" {
		t.Fatalf("theme preview %q", m.theme.Name)
	}
}

func TestPasteWindowNameLimit(t *testing.T) {
	m, _ := withConfig(t, config.Defaults().Keys)
	m.startRename()
	m.Update(tea.PasteMsg{Content: strings.Repeat("界", maxWindowName+3)})
	if len(m.rename.text) != maxWindowName || !strings.HasPrefix(string(m.rename.text), "dev") {
		t.Fatalf("window name %q", string(m.rename.text))
	}
}

func TestCommandDescriptionsMarkClipping(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {120, 40}, {30, 12}} {
		m, _ := openPrompt(t, size[0], size[1])
		m.prompt.sel = 4
		layout, ok := m.promptLayout()
		if !ok || !strings.Contains(ansi.Strip(layout.box), "…") {
			t.Fatalf("%v: no clipped description marker:\n%s", size, ansi.Strip(layout.box))
		}
	}
}

func TestPromptPasteGolden(t *testing.T) {
	for _, mode := range []string{"window", "commands", "session"} {
		for _, size := range [][2]int{{80, 24}, {120, 40}} {
			t.Run(fmt.Sprintf("%s%dx%d", mode, size[0], size[1]), func(t *testing.T) {
				m, _ := openPrompt(t, size[0], size[1])
				text := "help\r\n"
				switch mode {
				case "window":
					m.closePrompt(false)
					m.startRename()
					text = " pasted\r界 window"
				case "session":
					typeIn(m, "rename\r")
					m.Update(press('u', tea.ModCtrl, ""))
					text = "pasted\n界 session"
				}
				m.Update(tea.PasteMsg{Content: text})
				golden.RequireEqual(t, m.View().Content)
			})
		}
	}
}

func TestPastePromptWhileShellStarts(t *testing.T) {
	for _, mode := range []string{"window", "commands"} {
		t.Run(mode, func(t *testing.T) {
			m, _ := openPrompt(t, 80, 24)
			if mode == "window" {
				m.closePrompt(false)
				m.startRename()
			}
			m.SetPendingShell()
			m.Update(tea.PasteMsg{Content: "hello"})
			if len(m.early) != 0 {
				t.Fatal("prompt paste queued for shell")
			}
			if mode == "window" {
				if got := string(m.rename.text); got != "devhello" {
					t.Fatalf("window name %q", got)
				}
			} else if m.prompt.input != "hello" {
				t.Fatalf("command input %q", m.prompt.input)
			}
		})
	}
}

func TestPasteOverlayHoldsUnderlyingPrompt(t *testing.T) {
	m, _ := openPrompt(t, 80, 24)
	m.over = &overlay{}
	m.Update(tea.PasteMsg{Content: "hello"})
	if m.prompt.input != "" {
		t.Fatalf("paste reached covered prompt: %q", m.prompt.input)
	}
}
