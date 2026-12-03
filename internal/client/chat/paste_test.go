package chat

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/golden"
)

func TestPasteLineBreaks(t *testing.T) {
	for name, lineBreak := range map[string]string{"CR": "\r", "CRLF": "\r\n", "LF": "\n"} {
		t.Run(name, func(t *testing.T) {
			m, _ := newChat(80, 24)
			typeText(m, "before after")
			m.Key(key(tea.KeyHome, 0, ""))
			for range len("before ") {
				m.Key(key(tea.KeyRight, 0, ""))
			}
			m.Paste("first" + lineBreak + "界 second" + lineBreak)
			const want = "before first\n界 second\nafter"
			if got := string(m.input); got != want {
				t.Fatalf("draft = %q, want %q", got, want)
			}
			if len(m.Chat().Entries) != 0 || m.Chat().Running {
				t.Fatal("paste started a turn")
			}
			if in := m.Key(key(tea.KeyEnter, 0, "")); in == nil || in.Text != want {
				t.Fatalf("explicit Enter = %#v, want pasted draft", in)
			}
		})
	}
}

func pasteGolden(t *testing.T, cols, rows int) {
	m, _ := newChat(cols, rows)
	m.Paste("First pasted line\r界 second pasted line\r\nThird pasted line\nFourth pasted line")
	golden.RequireEqual(t, strings.Join(m.View(), "\n"))
}

func TestPasteGolden80x24(t *testing.T)  { pasteGolden(t, 80, 24) }
func TestPasteGolden120x40(t *testing.T) { pasteGolden(t, 120, 40) }
