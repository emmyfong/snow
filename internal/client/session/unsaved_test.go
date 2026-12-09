package session

import (
	tea "charm.land/bubbletea/v2"
	"github.com/emmyfong/snow/internal/client/confirm"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/pkg/api"
	"testing"
)

func TestCloseDirtyTabAsks(t *testing.T) {
	for _, choice := range []confirm.Result{confirm.No, confirm.Alt, confirm.Yes} {
		var sent []api.Message
		m := New(func(msg api.Message) { sent = append(sent, msg) })
		v := newViewerPane(2, theme.Default())
		m.own[2] = v
		v.SetState(api.ViewerState{Path: "x", Tabs: []api.ViewerTab{{Path: "x"}}})
		req := v.LoadRequest()
		v.AcceptText(&api.FileText{Pane: 2, Path: "x", RequestID: req.RequestID, Hash: "base", Text: []byte("abc")})
		v.Key(tea.Key{Text: "i"})
		v.Key(tea.Key{Text: "z"})
		v.Key(tea.Key{Code: tea.KeyEscape})
		closeMsg := &api.SidePaneAction{Pane: 2, Action: api.ViewerActCloseTab, Args: map[string]string{api.ArgPath: "x", api.ArgViewerTab: "0"}}
		m.send(closeMsg)
		if m.confirm == nil || len(sent) > 0 {
			t.Fatal("dirty tab closed before confirmation")
		}
		m.confirmResult(choice)
		switch choice {
		case confirm.No:
			if len(sent) != 0 {
				t.Fatal("cancel sent a message")
			}
		case confirm.Alt:
			if len(sent) != 1 || sent[0] != closeMsg {
				t.Fatal("discard did not close")
			}
		case confirm.Yes:
			if len(sent) != 1 {
				t.Fatalf("save sent %d messages", len(sent))
			}
			save, ok := sent[0].(*api.FileSave)
			if !ok {
				t.Fatalf("sent %T before acknowledgement", sent[0])
			}
			m.ownMsg(&api.FileSaved{Pane: 2, Path: "x", RequestID: save.RequestID, Code: api.CodeChangedOnDisk, Error: "changed on disk"})
			for _, msg := range sent {
				if msg == closeMsg {
					t.Fatal("failed save closed tab")
				}
			}
		}
	}
}
