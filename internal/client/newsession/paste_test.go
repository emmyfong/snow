package newsession

import (
	tea "charm.land/bubbletea/v2"
	"fmt"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/emmyfong/snow/internal/client/theme"
	"testing"
)

func TestPasteFolderLineBreaks(t *testing.T) {
	for name, lineBreak := range map[string]string{"CR": "\r", "CRLF": "\r\n", "LF": "\n"} {
		t.Run(name, func(t *testing.T) {
			m := New("/work/")
			m.Paste("one" + lineBreak + "界 two")
			if got := m.Choice().Folder; got != "/work/one 界 two" {
				t.Fatalf("folder %q", got)
			}
			for range 2 {
				m.Key(tea.Key{Code: tea.KeyTab})
				m.Paste("ignored\r\ntext")
				if got := m.Choice().Folder; got != "/work/one 界 two" {
					t.Fatalf("unfocused folder changed: %q", got)
				}
			}
		})
	}
}

func TestFolderPasteGolden(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {120, 40}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			m := New("/work/")
			m.Paste("pasted\r界 folder\r\nwith\nspaces")
			box, _, _ := m.View(theme.Default(), size[0], size[1])
			golden.RequireEqual(t, box)
		})
	}
}
