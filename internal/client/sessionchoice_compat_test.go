package client

import (
	"encoding/json"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/emmyfong/snow/internal/client/home"
	"github.com/emmyfong/snow/internal/client/newsession"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/pkg/api"
)

func sessionChoiceWelcome(t *testing.T, supported bool) *api.Welcome {
	t.Helper()
	body := `{"serverVersion":"old","protocol":7}`
	if supported {
		body = `{"serverVersion":"test","protocol":7,"sessionStartChoices":true}`
	}
	var welcome api.Welcome
	if err := json.Unmarshal([]byte(body), &welcome); err != nil {
		t.Fatal(err)
	}
	return &welcome
}

func TestOldServerRefusesExplicitSessionChoices(t *testing.T) {
	for _, start := range []string{newsession.StartShell, newsession.StartClaudeCode} {
		for _, preset := range []string{"", "review"} {
			t.Run(start+"/"+preset, func(t *testing.T) {
				var sent []api.Message
				a := newHomeApp(func(message api.Message) { sent = append(sent, message) }, "test", "/work", theme.Default())
				a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
				a.Update(sessionChoiceWelcome(t, false))
				a.askRestart(versionMismatch())
				a.Update(tea.KeyPressMsg(tea.Key{Code: 'n', Text: "n"}))
				a.Update(home.OpenMsg{Create: true, Runtime: start, Connection: "ready", Layout: preset})
				for _, message := range sent {
					if request, ok := message.(*api.Attach); ok {
						t.Errorf("old server received Attach %+v for explicit session choices", request)
					}
				}
				if _, ok := a.screen.(*home.Model); !ok || a.opening || a.result.Session != "" {
					t.Fatalf("refusal left home: screen=%T opening=%v result=%+v", a.screen, a.opening, a.result)
				}
				if view := ansi.Strip(a.View().Content); !strings.Contains(view, "Restart the Snow server") {
					t.Fatalf("home does not explain the restart:\n%s", view)
				}
				sent = nil
				a.Update(home.OpenMsg{Session: "existing"})
				if len(sent) == 0 {
					t.Fatal("ordinary attach is blocked after refusing the dialog")
				}
				if request, ok := sent[0].(*api.Attach); !ok || request.Session != "existing" || request.Create {
					t.Fatalf("ordinary attach after refusal sent %+v", sent)
				}
			})
		}
	}
}

func TestOldServerKeepsOrdinarySessionRequests(t *testing.T) {
	for _, choice := range []home.OpenMsg{{Session: "typed", Create: true}, {Session: "existing"}, {Create: true, Login: true}} {
		t.Run(choice.Session, func(t *testing.T) {
			var sent []api.Message
			a := newHomeApp(func(message api.Message) { sent = append(sent, message) }, "test", "/work", theme.Default())
			a.Update(sessionChoiceWelcome(t, false))
			a.Update(choice)
			for _, message := range sent {
				if request, ok := message.(*api.Attach); ok {
					if request.Session != choice.Session || request.Create != choice.Create || request.FirstKind != "" || request.SkipProjectLayout {
						t.Errorf("ordinary Attach %+v, want unchanged request %+v", request, choice)
					}
					return
				}
			}
			t.Fatal("old server did not receive an ordinary Attach")
		})
	}
}

func TestSessionChoiceRestartGolden80x24(t *testing.T)  { sessionChoiceRestartGolden(t, 80, 24) }
func TestSessionChoiceRestartGolden120x40(t *testing.T) { sessionChoiceRestartGolden(t, 120, 40) }

func sessionChoiceRestartGolden(t *testing.T, cols, rows int) {
	a := newHomeApp(func(api.Message) {}, "test", "/work", theme.Default())
	a.Update(tea.WindowSizeMsg{Width: cols, Height: rows})
	a.Update(sessionChoiceWelcome(t, false))
	a.Update(home.OpenMsg{Create: true, Runtime: newsession.StartShell})
	golden.RequireEqual(t, a.View().Content)
}

func TestSameBuildWithoutSessionChoiceCapability(t *testing.T) {
	var sent []api.Message
	welcome := sessionChoiceWelcome(t, false)
	a := newHomeApp(func(message api.Message) { sent = append(sent, message) }, welcome.ServerVersion, "/work", theme.Default())
	a.Update(welcome)
	a.Update(home.OpenMsg{Create: true, Runtime: newsession.StartShell})
	if len(sent) != 0 {
		t.Fatalf("matching build label without capability sent %+v", sent)
	}
	if _, ok := a.screen.(*home.Model); !ok {
		t.Fatalf("matching build label left home: %T", a.screen)
	}
}
