package session

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/emmyfong/snow/internal/client/clipboard"
	"github.com/emmyfong/snow/internal/client/keys"
	"github.com/emmyfong/snow/internal/client/menu"
)

// TestCopyPaneReference: the copied text names the pane and the window the
// same way list_panes does.
func TestCopyPaneReference(t *testing.T) {
	m, _ := pickerScreen(t, 80, 24) // pane 2 in window 1 "dev"
	log := &clipboardLog{}
	m.setClip = log.set
	if cmd := m.runFromMenu(keys.CopyPaneReference); cmd == nil {
		t.Fatal("copy pane reference did nothing")
	}
	want := `pane 2: window 1 "dev"`
	if len(log.texts) != 1 || log.texts[0] != want {
		t.Fatalf("copied %q, want %q", log.texts, want)
	}
	if got := statusLine(m); !strings.Contains(got, "Copied pane reference: "+want) {
		t.Errorf("status %q, want the copied reference", got)
	}
}

// TestCopyPaneReferenceOfferedForTerminalPanes: the menu offers the reference
// for a terminal pane and hides it for a pane the client draws.
func TestCopyPaneReferenceOfferedForTerminalPanes(t *testing.T) {
	terminal, _ := pickerScreen(t, 80, 24)
	if !hasAction(terminal.paneMenuItems(), keys.CopyPaneReference) {
		t.Error("terminal pane menu lacks Copy pane reference")
	}

	chat, _ := chatScreen(t, 100, 30)
	if hasAction(chat.paneMenuItems(), keys.CopyPaneReference) {
		t.Error("chat pane menu offers Copy pane reference")
	}
}

func hasAction(items []menu.Item, action string) bool {
	for _, it := range items {
		if it.Action == action {
			return true
		}
	}
	return false
}

// TestPaneReferenceMenuGolden finds the copy row in the menu at both sizes.
func TestPaneReferenceMenuGolden80x24(t *testing.T)  { menuGolden(t, 80, 24, 50, 3) }
func TestPaneReferenceMenuGolden120x40(t *testing.T) { menuGolden(t, 120, 40, 70, 5) }

// TestPaneReferenceClipboardFailure: a failed copy shows the error and takes
// back the notice that claimed a copy.
func TestPaneReferenceClipboardFailure(t *testing.T) {
	m, _ := pickerScreen(t, 80, 24)
	m.setClip = func(string) tea.Cmd {
		return func() tea.Msg { return clipboard.ErrMsg{Err: errors.New("clipboard busy")} }
	}
	cmd := m.runFromMenu(keys.CopyPaneReference)
	batch, ok := cmd().(tea.BatchMsg)
	if !ok || len(batch) == 0 {
		t.Fatalf("copy command = %T, want a batch with the clipboard command first", cmd())
	}
	m.Update(batch[0]())
	if got := statusLine(m); !strings.Contains(got, "copy to the clipboard: clipboard busy") {
		t.Errorf("status %q, want the clipboard error", got)
	}
	if strings.Contains(statusLine(m), "Copied") {
		t.Errorf("status still claims a copy: %q", statusLine(m))
	}
	if m.notice != "" {
		t.Errorf("notice %q remains after a failed copy", m.notice)
	}
}
