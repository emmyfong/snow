package viewer

import (
	tea "charm.land/bubbletea/v2"
	"fmt"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/pkg/api"
	"strings"
	"testing"
)

func TestViewerSaveAcknowledgementPreservesNewEdits(t *testing.T) {
	m := New(7, theme.Default())
	m.SetSize(80, 24)
	m.SetState(api.ViewerState{Path: "x", Tabs: []api.ViewerTab{{Path: "x"}}})
	req := m.LoadRequest()
	if req == nil {
		t.Fatal("no read request")
	}
	m.AcceptText(&api.FileText{Pane: 7, Path: "x", RequestID: req.RequestID, Hash: "original", Text: []byte("old")})
	typeKey := func(r rune) api.Message { return m.Key(tea.Key{Code: r, Text: string(r)}) }
	typeKey('A')
	mark, ok := typeKey('!').(*api.SidePaneAction)
	if !ok || mark.Action != api.ViewerActMarkDirty {
		t.Fatal("first edit did not protect tab")
	}
	m.Key(tea.Key{Code: tea.KeyEscape})
	for _, r := range ":wq" {
		typeKey(r)
	}
	save, ok := m.Key(tea.Key{Code: tea.KeyEnter}).(*api.FileSave)
	if !ok || string(save.Text) != "old!" || save.BaseHash != "original" {
		t.Fatalf("save %+v", save)
	}
	typeKey('A')
	typeKey('?')
	m.Key(tea.Key{Code: tea.KeyEscape})
	if closeMsg := m.Saved(&api.FileSaved{Pane: 7, Path: "x", RequestID: save.RequestID, Hash: "new"}); closeMsg != nil {
		t.Fatalf("closed after later edits: %+v", closeMsg)
	}
	if len(m.Unsaved()) != 1 || m.documents["x"].buffer.Text() != "old!?" {
		t.Fatal("lost later edits")
	}
}

func TestReadOnlyRefusesEdit(t *testing.T) {
	m := New(2, theme.Default())
	m.SetSize(80, 24)
	m.SetState(api.ViewerState{Path: "x", Tabs: []api.ViewerTab{{Path: "x"}}, Lines: []api.ViewerLine{{Number: 1, Text: "one two"}}})
	req := m.LoadRequest()
	m.AcceptText(&api.FileText{RequestID: req.RequestID, Path: "x", ReadOnly: "Mixed line endings"})
	m.Key(key("w"))
	_, col := m.documents["x"].buffer.Position()
	if col != 4 {
		t.Fatalf("read-only motion at col %d", col)
	}
	m.Key(key("i"))
	if m.documents["x"].buffer.Mode() != "NORMAL" || len(m.Unsaved()) != 0 {
		t.Fatal("edited read-only file")
	}
}

func TestViewerEditGolden(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {120, 40}} {
		for _, mode := range []string{"normal", "insert", "visual", "search"} {
			t.Run(fmt.Sprintf("%s-%dx%d", mode, size[0], size[1]), func(t *testing.T) {
				m := New(7, theme.Default())
				m.SetSize(size[0], size[1])
				m.SetState(api.ViewerState{Path: "main.go", Tabs: []api.ViewerTab{{Path: "main.go"}}})
				req := m.LoadRequest()
				m.AcceptText(&api.FileText{Pane: 7, Path: "main.go", RequestID: req.RequestID, Hash: "base", Text: []byte("package main\n\nfunc main() {}\n")})
				switch mode {
				case "insert":
					m.Key(key("A"))
					m.Paste(" // edited")
				case "visual":
					m.Key(key("v"))
					m.Key(key("e"))
				case "search":
					for _, k := range "/main" {
						m.Key(key(string(k)))
					}
				}
				golden.RequireEqual(t, strings.Join(m.View(), "\n"))
			})
		}
	}
}

func TestOversizeSaveAndReload(t *testing.T) {
	m := New(7, theme.Default())
	m.SetState(api.ViewerState{Path: "x", Tabs: []api.ViewerTab{{Path: "x"}}})
	req := m.LoadRequest()
	m.AcceptText(&api.FileText{Pane: 7, Path: "x", RequestID: req.RequestID, Hash: "base", Text: []byte("a")})
	d := m.documents["x"]
	d.buffer.Key("i")
	d.buffer.Paste(strings.Repeat("z", 800<<10))
	d.buffer.Key("esc")
	if mark := m.DirtyUpdate("x"); mark == nil {
		t.Fatal("missing dirty mark")
	}
	if msg := m.command(d, "w"); msg != nil || d.saving != "" || !d.buffer.Dirty() {
		t.Fatal("oversize save must stay local and editable")
	}
	reload := m.command(d, "e!").(*api.FileTextRequest)
	m.AcceptText(&api.FileText{Pane: 7, Path: "x", RequestID: reload.RequestID, ReadOnly: "read failed"})
	if len(m.Unsaved()) != 1 {
		t.Fatal("failed reload lost edits")
	}
	reload = m.command(m.documents["x"], "e!").(*api.FileTextRequest)
	m.AcceptText(&api.FileText{Pane: 7, Path: "x", RequestID: reload.RequestID, Hash: "fresh", Text: []byte("fresh")})
	if mark := m.DirtyUpdate("x"); mark == nil || mark.Args["dirty"] != "false" {
		t.Fatal("reload did not clear shared mark")
	}
}
