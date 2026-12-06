package runtimepick

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/emmyfong/snow/internal/client/authpick"
	"github.com/emmyfong/snow/internal/client/picker"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/pkg/api"
)

var (
	checkedAt = time.Now().Add(-3 * time.Minute)
	ready     = api.RuntimeConnection{ID: "k3j9qa7c2m", Name: "Claude Code", Auth: "subscription", Environment: "This machine", Status: "signed-in", Ready: true, CheckedAt: checkedAt}
	keyed     = api.RuntimeConnection{ID: "p0x7d3lw8e", Name: "Claude Code", Auth: "api-key", Environment: "This machine", Status: "key-saved"}
	wsl       = api.RuntimeConnection{ID: "u2vb6t1yno", Name: "Claude Code", Auth: "subscription", Environment: "WSL Ubuntu", Status: "unknown"}
	out       = api.RuntimeConnection{ID: "r5s8w2ehzk", Name: "Claude Code", Auth: "subscription", Environment: "WSL Ubuntu", Status: "signed-out"}
	blocked   = api.RuntimeConnection{ID: "b7c4f9q1ad", Name: "Claude Code", Auth: "api-key", Environment: "This machine", Status: "blocked",
		Reason: "Your organization requires Claude subscription sign-in, and Claude Code refuses API keys."}
)

func TestReady(t *testing.T) {
	for _, tc := range []struct {
		name string
		c    api.RuntimeConnection
		want bool
	}{
		{"signed in and ready", api.RuntimeConnection{Status: api.RuntimeStatusSignedIn, Ready: true}, true},
		{"key saved and ready", api.RuntimeConnection{Status: api.RuntimeStatusKeySaved, Ready: true}, true},
		{"unknown", api.RuntimeConnection{Status: api.RuntimeStatusUnknown, Ready: true}, false},
		{"signed out", api.RuntimeConnection{Status: api.RuntimeStatusSignedOut, Ready: true}, false},
		{"blocked", api.RuntimeConnection{Status: api.RuntimeStatusBlocked, Ready: true}, false},
		{"not ready", api.RuntimeConnection{Status: api.RuntimeStatusSignedIn}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Ready(tc.c); got != tc.want {
				t.Fatalf("Ready(%+v) = %t, want %t", tc.c, got, tc.want)
			}
		})
	}
}

func picked(connections ...api.RuntimeConnection) *Model {
	m := New()
	m.SetList(&api.RuntimeConnections{Connections: connections})
	return m
}

// open selects the connection on row i and opens its choices.
func open(t *testing.T, m *Model, i int) {
	t.Helper()
	m.list.Select(i)
	if got := m.Key(tea.Key{Code: tea.KeyEnter}); got != picker.Accepted || m.Action().Kind != api.RuntimeStatus {
		t.Fatalf("opening a connection did not check its status: %v", got)
	}
}

func labels(m *Model) []string {
	var out []string
	for _, c := range m.choices {
		out = append(out, c.label)
	}
	return out
}

// TestRuntimeStatusNamesRoute: every status names its route and state for
// both routes. The ready word follows the label, and unknown never reads as
// signed out.
func TestRuntimeStatusNamesRoute(t *testing.T) {
	for _, auth := range []string{"subscription", "api-key"} {
		route := "Claude plan"
		if auth == "api-key" {
			route = "API key"
		}
		type stateCase struct {
			status string
			state  string
			ready  bool
		}
		tests := []stateCase{
			{api.RuntimeStatusSignedIn, "signed in", false},
			{api.RuntimeStatusSignedIn, "signed in, ready", true},
			{api.RuntimeStatusKeySaved, "saved", false},
			{api.RuntimeStatusKeySaved, "saved, ready", true},
			{api.RuntimeStatusBlocked, "blocked", false},
			{api.RuntimeStatusUnknown, "not checked", false},
			{"", "not checked", false},
		}
		if auth == "api-key" {
			tests = append(tests, stateCase{api.RuntimeStatusSignedOut, "none", false})
		} else {
			tests = append(tests, stateCase{api.RuntimeStatusSignedOut, "signed out", false})
		}
		for _, tt := range tests {
			t.Run(route+" "+tt.status+" "+tt.state, func(t *testing.T) {
				c := api.RuntimeConnection{Auth: auth, Status: tt.status, Ready: tt.ready}
				want := route + ", " + tt.state
				if got := statusText(c); got != want {
					t.Fatalf("statusText = %q, want %q", got, want)
				}
				if tt.status != api.RuntimeStatusSignedIn && tt.status != api.RuntimeStatusKeySaved &&
					strings.HasSuffix(statusText(c), "ready") {
					t.Fatalf("a %q connection reads ready", tt.status)
				}
			})
		}
	}
}

// TestSignInSentence: a signed-in connection shows the exact sentence once,
// with its own name, and says when it was checked.
func TestSignInSentence(t *testing.T) {
	now := time.Now()
	c := api.RuntimeConnection{ID: "c1", Name: "Work", Auth: "subscription",
		Status: api.RuntimeStatusSignedIn, CheckedAt: now.Add(-3 * time.Minute)}
	want := "Your Snow connection 'Work' is signed in. It uses your Claude plan allowance. An API key bills per token."
	lines := connectionDetail(c, now)
	seen := 0
	for _, line := range lines {
		if line == want {
			seen++
		}
	}
	if seen != 1 {
		t.Fatalf("the sentence appears %d times in %q, want once", seen, lines)
	}
	if !strings.Contains(strings.Join(lines, "\n"), "checked 3m ago") {
		t.Fatalf("detail does not say when it was checked: %q", lines)
	}
	if got := authpick.SignedInSentence(c.Name); got != want {
		t.Fatalf("SignedInSentence = %q, want %q", got, want)
	}
}

// TestBlockedOffersNoSignIn: a connection the policy blocks offers no way to
// use it or sign in, and shows why.
func TestBlockedOffersNoSignIn(t *testing.T) {
	m := picked(blocked)
	open(t, m, 0)
	for _, label := range labels(m) {
		if label == "Use for this chat" || label == "Enter an API key" || label == "Sign in" {
			t.Fatalf("blocked connection offers %q", label)
		}
	}
	if !strings.Contains(viewText(m, 120, 40), "requires Claude subscription") {
		t.Fatal("policy reason not shown")
	}
}

// TestRouteChoices: a subscription connection offers sign-in in Snow; an
// API-key connection offers a key, saved only for it.
func TestRouteChoices(t *testing.T) {
	m := picked(out, keyed)
	open(t, m, 0)
	if got := labels(m); got[1] != "Sign in" {
		t.Fatalf("subscription choices: %q", got)
	}
	m.Key(tea.Key{Code: tea.KeyEscape})
	m = picked(out, keyed)
	open(t, m, 1)
	if got := labels(m); got[1] != "Enter an API key" {
		t.Fatalf("API-key choices: %q", got)
	}
}

// TestKeyNeverFormatted: an action that holds a pasted key never shows it.
func TestKeyNeverFormatted(t *testing.T) {
	a := Action{Kind: api.RuntimeSaveKey, Connection: "c", Key: "sk-ant-secret"}
	if s := fmt.Sprintf("%v %+v %#v %s", a, a, a, a); strings.Contains(s, "sk-ant-secret") {
		t.Fatalf("formatted action shows the key: %s", s)
	}
}

func viewText(m *Model, cols, rows int) string {
	box, _, _ := m.View(theme.Default(), cols, rows)
	return ansi.Strip(box)
}

// TestPickerGolden covers each state at both sizes: the first run, the list
// with every kind of state, one connection signed out, a blocked one, and a
// refused operation.
func TestPickerGolden(t *testing.T) {
	first := func() *Model {
		m := New()
		m.SetList(&api.RuntimeConnections{Connections: []api.RuntimeConnection{}, Ignored: []string{"ANTHROPIC_API_KEY"}})
		return m
	}
	list := func() *Model { return picked(ready, keyed, wsl, blocked) }
	signedOut := func() *Model {
		m := picked(out)
		m.list.Select(0)
		m.Key(tea.Key{Code: tea.KeyEnter})
		return m
	}
	block := func() *Model {
		m := picked(blocked)
		m.list.Select(0)
		m.Key(tea.Key{Code: tea.KeyEnter})
		return m
	}
	refused := func() *Model {
		m := signedOut()
		m.SetList(&api.RuntimeConnections{Connections: []api.RuntimeConnection{out}, State: "error",
			Message: "claude is not installed in this WSL distribution. Install Claude Code in WSL Ubuntu."})
		return m
	}
	confirm := func() *Model {
		m := picked(ready)
		m.list.Select(0)
		m.Key(tea.Key{Code: tea.KeyEnter})
		m.list.Select(len(m.choices) - 2)
		m.Key(tea.Key{Code: tea.KeyEnter})
		return m
	}
	for _, tt := range []struct {
		name string
		m    func() *Model
	}{{"first", first}, {"list", list}, {"signedout", signedOut}, {"blocked", block}, {"refused", refused}, {"remove", confirm}} {
		for _, size := range []struct{ cols, rows int }{{80, 24}, {120, 40}} {
			t.Run(fmt.Sprintf("%s_%dx%d", tt.name, size.cols, size.rows), func(t *testing.T) {
				box, _, _ := tt.m().View(theme.Default(), size.cols, size.rows)
				golden.RequireEqual(t, box)
			})
		}
	}
}

// TestFailureKeepsReason: after a refused operation the failure shows, and
// the connection's own reason stays visible beside it.
func TestFailureKeepsReason(t *testing.T) {
	unknown := api.RuntimeConnection{ID: "u2vb6t1yno", Name: "Claude Code", Auth: "subscription", Environment: "This machine",
		Status: "unknown", Reason: "claude did not answer"}
	m := picked(unknown)
	open(t, m, 0)
	m.SetList(&api.RuntimeConnections{Connections: []api.RuntimeConnection{unknown}, State: "error", Message: "Sign-in refused."})
	if text := viewText(m, 120, 40); !strings.Contains(text, "Sign-in refused.") || !strings.Contains(text, "did not answer") {
		t.Fatalf("view lost the failure or the reason:\n%s", text)
	}
}

// choose selects the row labeled label and presses Enter.
func choose(t *testing.T, m *Model, label string) picker.Result {
	t.Helper()
	for i, c := range m.choices {
		if c.label == label {
			m.list.Select(i)
			return m.Key(tea.Key{Code: tea.KeyEnter})
		}
	}
	t.Fatalf("no choice %q in %q", label, labels(m))
	return picker.Open
}

// TestAddKeyAsksForKeyFirst: adding an API key connection asks for the key
// before anything is created. Esc creates nothing; Enter sends the key with
// the create (#290).
func TestAddKeyAsksForKeyFirst(t *testing.T) {
	m := picked()
	if got := choose(t, m, "Add: use an API key"); got != picker.Open || m.key == nil {
		t.Fatalf("adding a key connection did not ask for the key: %v", got)
	}
	m.Key(tea.Key{Code: tea.KeyEscape})
	if m.key != nil || m.Action().Kind != "" {
		t.Fatal("Esc left the key field open or chose an action")
	}
	choose(t, m, "Add: use an API key")
	m.Paste("sk-ant-new")
	if got := m.Key(tea.Key{Code: tea.KeyEnter}); got != picker.Accepted {
		t.Fatalf("submitting the key: %v", got)
	}
	if a := m.Action(); a.Kind != api.RuntimeCreate || a.Auth != "api-key" || a.Key != "sk-ant-new" {
		t.Fatalf("action = %v (auth %q), want create with the key", a, a.Auth)
	}
	m.SetList(&api.RuntimeConnections{State: "error", Message: "Snow could not save the key."})
	if m.key == nil || !strings.Contains(viewText(m, 120, 40), "could not save") {
		t.Fatal("a refused key closed the field or hid why")
	}
}

// TestRemoveAsksFirst: removing a connection asks before it acts, and
// "Keep it" goes back without acting.
func TestRemoveAsksFirst(t *testing.T) {
	m := picked(ready)
	open(t, m, 0)
	if got := choose(t, m, "Remove connection"); got != picker.Open {
		t.Fatalf("remove acted without asking: %v", got)
	}
	if m.choices[m.list.Selected()].label != "Keep it" {
		t.Fatal("the question does not start on Keep it")
	}
	if !strings.Contains(viewText(m, 120, 40), "saved chats stay") {
		t.Fatalf("the question does not say what stays:\n%s", viewText(m, 120, 40))
	}
	choose(t, m, "Keep it")
	if got := labels(m); got[0] != "Use for this chat" {
		t.Fatalf("Keep it did not go back: %q", got)
	}
	choose(t, m, "Remove connection")
	if got := choose(t, m, "Remove"); got != picker.Accepted {
		t.Fatalf("confirming remove: %v", got)
	}
	if a := m.Action(); a.Kind != api.RuntimeRemove || a.Connection != ready.ID {
		t.Fatalf("action = %v, want remove %s", a, ready.ID)
	}
	m.SetList(&api.RuntimeConnections{Connections: []api.RuntimeConnection{}, State: "updated"})
	if got := labels(m); got[0] != "Add: sign in with a Claude plan" {
		t.Fatalf("after removal: %q", got)
	}
}
