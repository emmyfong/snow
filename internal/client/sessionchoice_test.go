package client

import (
	"testing"

	"github.com/emmyfong/snow/internal/client/home"
	"github.com/emmyfong/snow/internal/client/newsession"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/pkg/api"
)

func TestDialogAttachCarriesSessionChoices(t *testing.T) {
	for _, start := range []string{newsession.StartShell, newsession.StartClaudeCode} {
		for _, preset := range []string{"", "review"} {
			t.Run(start+"/"+preset, func(t *testing.T) {
				var sent []api.Message
				a := newHomeApp(func(message api.Message) { sent = append(sent, message) }, "test", "/work", theme.Default())
				a.Update(sessionChoiceWelcome(t, true))
				a.Update(home.OpenMsg{Create: true, Runtime: start, Connection: "ready", Layout: preset, Profile: "Ubuntu"})
				var attach *api.Attach
				for _, message := range sent {
					if request, ok := message.(*api.Attach); ok {
						attach = request
					}
				}
				if attach == nil {
					t.Fatal("no Attach sent")
				}
				kind := api.PaneChat
				if start == newsession.StartShell {
					kind = api.PaneTerminal
				}
				if attach.FirstKind != kind || !attach.SkipProjectLayout || attach.Profile != "Ubuntu" {
					t.Errorf("Attach choices %+v, want first kind %s, skip remembered layout, and Ubuntu", attach, kind)
				}
				sent = nil
				a.Update(&api.Layout{Session: "0", Active: 0, Windows: []api.WindowInfo{{Index: 0, Panes: []api.PaneInfo{{ID: 7, Kind: kind, Focused: true}}}}})
				layouts := 0
				for _, message := range sent {
					if command, ok := message.(*api.Command); ok {
						if command.Op != api.OpLayout || command.Target != 7 || command.Args[api.ArgName] != preset {
							t.Errorf("unexpected startup command %+v", command)
						}
						layouts++
					}
				}
				want := 0
				if preset != "" {
					want = 1
				}
				if layouts != want {
					t.Errorf("%d layout commands, want %d", layouts, want)
				}
			})
		}
	}
}
