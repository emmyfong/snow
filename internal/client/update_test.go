package client

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/emmyfong/snow/internal/client/session"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/pkg/api"
)

func TestUpdateHintShowsOnReturnHome(t *testing.T) {
	a := newHomeApp(func(api.Message) {}, "v0.1.0", "", theme.Default())
	a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	openSession(t, a, "api")

	a.Update(updateAvailableMsg("v0.2.0"))
	if strings.Contains(a.View().Content, "snow update") {
		t.Fatal("update hint appeared in the session")
	}
	a.Update(session.DetachMsg{})
	if got := a.View().Content; !strings.Contains(got, "Run snow update for v0.2.0") {
		t.Fatal("update hint was lost when returning to the home page")
	}
}
