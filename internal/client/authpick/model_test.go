package authpick

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/pkg/api"
)

func key(code rune) tea.Key { return tea.Key{Code: code} }

func text(s string) tea.Key { return tea.Key{Code: []rune(s)[0], Text: s} }

func typeText(m *Model, s string) {
	for _, r := range s {
		m.Key(text(string(r)))
	}
}

// providers is one connected provider and one without a key.
func providers() []api.ProviderAuth {
	return []api.ProviderAuth{
		{Name: "anthropic", Title: "Anthropic", KeyURL: "https://console.anthropic.com/settings/keys",
			Source: "OS credential store", Connected: true},
		{Name: "openai", Title: "OpenAI"},
	}
}

func open(t *testing.T) *Model {
	t.Helper()
	m := New()
	m.SetList(providers())
	return m
}

// TestEnterOpensKeyAndSubmits: Enter opens the key field, typing fills it,
// and Enter sends it for a check.
func TestEnterOpensKeyAndSubmits(t *testing.T) {
	m := open(t)
	m.Key(key(tea.KeyEnter))
	if m.stage != stageKey {
		t.Fatalf("Enter left stage %v, want the key field", m.stage)
	}
	typeText(m, "sk-test-123")
	if got := m.KeyValue(); got != "sk-test-123" {
		t.Fatalf("key %q", got)
	}
	if r := m.Key(key(tea.KeyEnter)); r != Submit {
		t.Fatalf("Enter: %v, want Submit", r)
	}
	if !m.Checking() {
		t.Fatal("the picker does not say it is checking")
	}
	if p, ok := m.Provider(); !ok || p.Name != "anthropic" {
		t.Fatalf("provider %+v, %v", p, ok)
	}
}

// TestFailKeepsTheKey: a refused key returns to the field with the key and
// the reason, so the user can correct it.
func TestFailKeepsTheKey(t *testing.T) {
	m := open(t)
	m.Key(key(tea.KeyEnter))
	typeText(m, "sk-bad")
	m.Key(key(tea.KeyEnter))
	m.Fail("the provider rejected the key")
	if m.stage != stageKey {
		t.Fatalf("stage %v, want the key field", m.stage)
	}
	if got := m.KeyValue(); got != "sk-bad" {
		t.Fatalf("key %q after a failure", got)
	}
	if !strings.Contains(m.note, "rejected") {
		t.Fatalf("note %q", m.note)
	}
}

// TestSavedReturnsToList: a saved key returns to the provider list, selects
// the provider, and says where the key went.
func TestSavedReturnsToList(t *testing.T) {
	m := open(t)
	m.Key(key(tea.KeyEnter))
	typeText(m, "sk-good")
	m.Key(key(tea.KeyEnter))
	m.Saved(&api.Login{Provider: "openai", LoginResult: api.LoginResult{
		Source: "OS credential store", Shadowed: true, Notice: "The fallback file is in use.",
	}})
	if m.stage != stageList {
		t.Fatalf("stage %v, want the provider list", m.stage)
	}
	if m.KeyValue() != "" {
		t.Fatalf("the key stayed: %q", m.KeyValue())
	}
	if p, _ := m.Provider(); p.Name != "openai" {
		t.Fatalf("selected %q, want openai", p.Name)
	}
	for _, want := range []string{"Saved to OS credential store.", "environment variable", "fallback file"} {
		if !strings.Contains(m.note, want) {
			t.Errorf("note %q does not hold %q", m.note, want)
		}
	}
}

// TestEsc: Esc closes the list, leaves the key field for the list, and
// closes while the server checks.
func TestEsc(t *testing.T) {
	m := open(t)
	if r := m.Key(key(tea.KeyEscape)); r != Cancelled {
		t.Fatalf("Esc on the list: %v, want Cancelled", r)
	}
	m = open(t)
	m.Key(key(tea.KeyEnter))
	if r := m.Key(key(tea.KeyEscape)); r != Open || m.stage != stageList {
		t.Fatalf("Esc in the key field: %v stage %v", r, m.stage)
	}
	m = open(t)
	m.Key(key(tea.KeyEnter))
	typeText(m, "sk-test")
	m.Key(key(tea.KeyEnter))
	if r := m.Key(key(tea.KeyEscape)); r != Cancelled {
		t.Fatalf("Esc while checking: %v, want Cancelled", r)
	}
}

// TestPaste: a pasted key lands in the field, never in the list.
func TestPaste(t *testing.T) {
	m := open(t)
	m.Paste("ignored")
	if m.KeyValue() != "" {
		t.Fatalf("a paste on the list filled the key: %q", m.KeyValue())
	}
	m.Key(key(tea.KeyEnter))
	m.Paste("sk-pasted\n")
	if got := m.KeyValue(); got != "sk-pasted" {
		t.Fatalf("pasted key %q", got)
	}
}

// TestSubmitRejects: an empty key and a key with spaces stay in the field
// with a note, and send nothing.
func TestSubmitRejects(t *testing.T) {
	for _, tt := range []struct {
		name string
		key  string
		want string
	}{
		{"empty", "", "Type the API key."},
		{"spaces", "sk two", "one word with no spaces"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := open(t)
			m.Key(key(tea.KeyEnter))
			typeText(m, tt.key)
			if r := m.Key(key(tea.KeyEnter)); r != Open {
				t.Fatalf("Enter: %v, want Open", r)
			}
			if m.stage != stageKey || !strings.Contains(m.note, tt.want) {
				t.Fatalf("stage %v note %q", m.stage, m.note)
			}
		})
	}
}

// TestSetListKeepsProvider: a fresh list keeps the provider the user chose.
func TestSetListKeepsProvider(t *testing.T) {
	m := open(t)
	m.Key(key(tea.KeyDown))
	if p, _ := m.Provider(); p.Name != "openai" {
		t.Fatalf("selected %q", p.Name)
	}
	m.SetList(append([]api.ProviderAuth{{Name: "other"}}, providers()...))
	if p, _ := m.Provider(); p.Name != "openai" {
		t.Fatalf("after a fresh list: %q", p.Name)
	}
}

// TestNoProviders: a picker with no providers says so and cannot ask for a
// key.
func TestNoProviders(t *testing.T) {
	m := New()
	box, _, _ := m.View(theme.Default(), 80, 24)
	if box == "" || !strings.Contains(box, "Loading providers.") {
		t.Fatalf("view:\n%s", box)
	}
	m.Key(key(tea.KeyEnter))
	if m.stage != stageList || m.note != "No providers." {
		t.Fatalf("stage %v note %q", m.stage, m.note)
	}
	m.SetList(nil)
	box, _, _ = m.View(theme.Default(), 80, 24)
	if !strings.Contains(box, "No providers.") {
		t.Fatalf("view:\n%s", box)
	}
}

// TestClick: a click on a provider opens its key field; a click outside
// closes the picker.
func TestClick(t *testing.T) {
	m := open(t)
	th := theme.Default()
	l, ok := m.layout(th, 80, 24)
	if !ok {
		t.Fatal("no layout")
	}
	if r := m.Click(th, 80, 24, l.x+2, l.listTop+1); r != Open {
		t.Fatalf("provider click: %v", r)
	}
	if m.stage != stageKey {
		t.Fatalf("stage %v, want the key field", m.stage)
	}
	if p, _ := m.Provider(); p.Name != "openai" {
		t.Fatalf("clicked provider %q", p.Name)
	}
	if r := m.Click(th, 80, 24, 0, 0); r != Cancelled {
		t.Fatalf("outside click: %v, want Cancelled", r)
	}
}

// TestMaskedKey: the picker draws one mask glyph per key rune and never the
// key itself.
func TestMaskedKey(t *testing.T) {
	m := open(t)
	m.Key(key(tea.KeyEnter))
	const secret = "sk-secret-123"
	typeText(m, secret)
	box, _, _ := m.View(theme.Default(), 80, 24)
	if strings.Contains(box, secret) || strings.Contains(ansi.Strip(box), secret) {
		t.Fatalf("the key is on screen:\n%s", ansi.Strip(box))
	}
	if !strings.Contains(ansi.Strip(box), strings.Repeat(theme.Default().Glyphs.Mask, len([]rune(secret)))) {
		t.Fatalf("the key is not masked:\n%s", ansi.Strip(box))
	}
}

// TestKeyStageShowsTheEnvironmentKey: the key field says which environment
// variable Snow reads first and where a saved key comes from.
func TestKeyStageShowsTheEnvironmentKey(t *testing.T) {
	m := New()
	m.SetList([]api.ProviderAuth{{Name: "anthropic", Title: "Anthropic",
		Source: "environment", EnvVar: "ANTHROPIC_API_KEY", Connected: true}})
	m.Key(key(tea.KeyEnter))
	box, _, _ := m.View(theme.Default(), 80, 24)
	s := ansi.Strip(box)
	for _, want := range []string{"A key is already saved from environment.", "Snow uses ANTHROPIC_API_KEY first."} {
		if !strings.Contains(s, want) {
			t.Errorf("the key field does not say %q:\n%s", want, s)
		}
	}
}

// TestLoginPickerGolden draws the provider list with a Claude Code row, the
// key field, and a refused key.
func TestLoginPickerGolden(t *testing.T) {
	th := theme.Default()
	list := func() *Model {
		m := New()
		m.SetList([]api.ProviderAuth{
			{Name: "anthropic", Title: "Anthropic", Connected: true},
			{Name: "openai", Title: "OpenAI", Connected: true},
			{Name: "claude-code", Title: "Claude Code", Runtime: "claude-code",
				SignIn: api.RuntimeStatusSignedIn, SignInAuth: "subscription",
				SignInAt: time.Now().Add(-3 * time.Minute)},
		})
		return m
	}
	for _, size := range []struct{ cols, rows int }{{80, 24}, {120, 40}} {
		t.Run(fmt.Sprintf("List_%dx%d", size.cols, size.rows), func(t *testing.T) {
			box, _, _ := list().View(th, size.cols, size.rows)
			golden.RequireEqual(t, box)
		})
	}
	keyStage := func(bindable bool) *Model {
		m := New()
		m.SetBindable(bindable)
		m.SetList(bindProviders())
		m.Key(key(tea.KeyEnter))
		return m
	}
	for _, size := range []struct{ cols, rows int }{{80, 24}, {120, 40}} {
		t.Run(fmt.Sprintf("Bind_%dx%d", size.cols, size.rows), func(t *testing.T) {
			box, _, _ := keyStage(true).View(th, size.cols, size.rows)
			golden.RequireEqual(t, box)
		})
		t.Run(fmt.Sprintf("KeyNoRow_%dx%d", size.cols, size.rows), func(t *testing.T) {
			box, _, _ := keyStage(false).View(th, size.cols, size.rows)
			golden.RequireEqual(t, box)
		})
	}
	t.Run("Key", func(t *testing.T) {
		m := open(t)
		m.Key(key(tea.KeyEnter))
		typeText(m, "sk-test-123")
		box, _, _ := m.View(th, 80, 24)
		golden.RequireEqual(t, box)
	})
	t.Run("Error", func(t *testing.T) {
		m := open(t)
		m.Key(key(tea.KeyEnter))
		typeText(m, "sk-bad")
		m.Key(key(tea.KeyEnter))
		m.Fail("anthropic rejected the key (401)")
		box, _, _ := m.View(th, 80, 24)
		golden.RequireEqual(t, box)
	})
}

// TestViewFitsEveryWindow: the box fits its window exactly at several
// sizes, and is empty when the window is too small.
func TestViewFitsEveryWindow(t *testing.T) {
	m := open(t)
	for _, size := range [][2]int{{80, 24}, {120, 40}, {40, 24}, {36, 16}} {
		box, x, y := m.View(theme.Default(), size[0], size[1])
		if box == "" {
			t.Fatalf("%v: no view", size)
		}
		lines := strings.Split(box, "\n")
		if len(lines) > size[1] || x < 0 || y < 0 {
			t.Fatalf("%v: box %d rows at %d,%d", size, len(lines), x, y)
		}
		for _, l := range lines {
			if w := ansi.StringWidth(l); w > size[0] {
				t.Fatalf("%v: a row is %d wide", size, w)
			}
		}
	}
	if box, _, _ := m.View(theme.Default(), 20, 6); box != "" {
		t.Fatalf("small window:\n%s", box)
	}
}

// TestNoKeyProvider: a provider that takes no key says so in the list,
// and Enter on it opens no key field.
func TestNoKeyProvider(t *testing.T) {
	m := New()
	m.SetList([]api.ProviderAuth{{Name: "omniroute", Connected: true, NoKey: true}, {Name: "openai", Title: "OpenAI"}})
	if s := status(m.providers[0]); s != "no key needed" {
		t.Fatalf("status %q", s)
	}
	if r := m.Key(key(tea.KeyEnter)); r != Open || m.stage != stageList {
		t.Fatalf("Enter: %v at stage %v; want the list to stay", r, m.stage)
	}
	if !strings.Contains(m.note, "omniroute takes no key") {
		t.Fatalf("note %q", m.note)
	}
	box, _, _ := m.View(theme.Default(), 80, 24)
	if !strings.Contains(ansi.Strip(box), "no key needed") {
		t.Fatalf("view:\n%s", ansi.Strip(box))
	}
}

// runtimeKey is the key field the connection picker opens for one Snow
// connection.
func runtimeKey() *Model {
	m := New()
	m.EnterKey(api.ProviderAuth{Name: "claude-code", Title: "Claude Code API key", Runtime: "claude-code"})
	return m
}

// TestRuntimeKeyGolden draws the connection key field, empty and typed, at
// both sizes.
func TestRuntimeKeyGolden(t *testing.T) {
	for _, size := range []struct{ cols, rows int }{{80, 24}, {120, 40}} {
		for _, typed := range []string{"", "sk-ant-123"} {
			name := "empty"
			if typed != "" {
				name = "typed"
			}
			t.Run(fmt.Sprintf("%s_%dx%d", name, size.cols, size.rows), func(t *testing.T) {
				m := runtimeKey()
				typeText(m, typed)
				box, _, _ := m.View(theme.Default(), size.cols, size.rows)
				golden.RequireEqual(t, box)
			})
		}
	}
}

// TestRuntimeKeyClicks: clicking "enter save key" submits the typed key,
// clicking "esc back" leaves the field, and a runtime provider in the list
// opens the connection picker instead of a key field.
func TestRuntimeKeyClicks(t *testing.T) {
	th := theme.Default()
	for _, tt := range []struct {
		hint  string
		want  Result
		stage stage
	}{{"enter save key", Submit, stageChecking}, {"esc back", Open, stageList}} {
		m := runtimeKey()
		typeText(m, "sk-ant-123")
		l, ok := m.layout(th, 80, 24)
		if !ok {
			t.Fatal("no layout")
		}
		rows := strings.Split(ansi.Strip(l.box), "\n")
		row := rows[l.hintY-l.y]
		x := strings.Index(row, tt.hint)
		if x < 0 {
			t.Fatalf("hint %q not on row %q", tt.hint, row)
		}
		if r := m.Click(th, 80, 24, l.x+ansi.StringWidth(row[:x]), l.hintY); r != tt.want || m.stage != tt.stage {
			t.Fatalf("click %q: %v in stage %v, want %v in stage %v", tt.hint, r, m.stage, tt.want, tt.stage)
		}
	}
	m := New()
	m.SetList([]api.ProviderAuth{{Name: "claude-code", Title: "Claude Code", Runtime: "claude-code"}})
	l, _ := m.layout(th, 80, 24)
	if r := m.Click(th, 80, 24, l.x+2, l.listTop); r != Runtime {
		t.Fatalf("runtime provider click: %v, want Runtime", r)
	}
	if r := m.Key(key(tea.KeyEnter)); r != Runtime {
		t.Fatalf("runtime provider Enter: %v, want Runtime", r)
	}
}

// bindProviders is a direct Anthropic row and a signed-in Claude Code row.
func bindProviders() []api.ProviderAuth {
	return []api.ProviderAuth{
		{Name: "anthropic", Title: "Anthropic"},
		{Name: "claude-code", Title: "Claude Code", Runtime: "claude-code",
			SignIn: api.RuntimeStatusSignedIn, SignInAuth: "subscription"},
	}
}

// bindOpen opens the Anthropic key stage with the bind row focusable.
func bindOpen(t *testing.T) *Model {
	t.Helper()
	m := New()
	m.SetBindable(true)
	m.SetList(bindProviders())
	m.Key(key(tea.KeyEnter))
	if box, _, _ := m.View(theme.Default(), 80, 24); box == "" {
		t.Fatal("the key stage did not draw")
	}
	return m
}

// TestDirectChatKeyStage: the bind row takes Enter and returns Runtime.
// Down moves to the key field, and typing or a paste goes to the field.
func TestDirectChatKeyStage(t *testing.T) {
	m := bindOpen(t)
	if !strings.Contains(ansi.Strip(bindBox(t, m)), "Bind this chat to 'Claude Code'") {
		t.Fatalf("key stage:\n%s", ansi.Strip(bindBox(t, m)))
	}
	if got := m.Key(key(tea.KeyEnter)); got != Runtime {
		t.Fatalf("Enter on the bind row = %v, want Runtime", got)
	}

	m = bindOpen(t)
	if got := m.Key(key(tea.KeyDown)); got != Open {
		t.Fatalf("Down = %v, want Open", got)
	}
	typeText(m, "sk-typed")
	if m.KeyValue() != "sk-typed" {
		t.Fatalf("typed key = %q, want the key field", m.KeyValue())
	}
	if got := m.Key(key(tea.KeyEnter)); got != Submit {
		t.Fatalf("Enter in the key field = %v, want Submit", got)
	}

	m = bindOpen(t)
	m.Paste("sk-pasted")
	if m.KeyValue() != "sk-pasted" {
		t.Fatalf("pasted key = %q, want the bind row to yield to the field", m.KeyValue())
	}

	m = bindOpen(t)
	typeText(m, "x")
	if m.KeyValue() != "x" {
		t.Fatalf("typing with the bind row focused gave %q, want the key field", m.KeyValue())
	}
}

// TestKeyStageWithoutClaudeCodeUnchanged: no signed-in Claude Code row, or
// no SetBindable, leaves the key field alone.
func TestKeyStageWithoutClaudeCodeUnchanged(t *testing.T) {
	providers := []api.ProviderAuth{
		{Name: "anthropic", Title: "Anthropic"},
		{Name: "claude-code", Title: "Claude Code", Runtime: "claude-code",
			SignIn: api.RuntimeStatusSignedOut, SignInAuth: "subscription"},
	}
	tests := []struct {
		name     string
		bindable bool
		list     []api.ProviderAuth
	}{
		{"signed out", true, providers},
		{"not bindable", false, bindProviders()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := New()
			m.SetBindable(tt.bindable)
			m.SetList(tt.list)
			m.Key(key(tea.KeyEnter))
			box := ansi.Strip(bindBox(t, m))
			if strings.Contains(box, "Bind this chat") || strings.Contains(box, SignedInSentence("Claude Code")) {
				t.Fatalf("key stage offered a bind row:\n%s", box)
			}
			if !strings.Contains(box, "key ") {
				t.Fatalf("key stage has no key field:\n%s", box)
			}
			if got := m.Key(key(tea.KeyEnter)); got != Open {
				t.Fatalf("Enter on the empty key field = %v, want Open", got)
			}
		})
	}
}

// bindBox draws m at 80x24 and returns its box.
func bindBox(t *testing.T, m *Model) string {
	t.Helper()
	box, _, _ := m.View(theme.Default(), 80, 24)
	return box
}

// TestBindRowNeedsRoom: a window too narrow for the whole row shows the key
// field only.
func TestBindRowNeedsRoom(t *testing.T) {
	m := bindOpen(t)
	box, _, _ := m.View(theme.Default(), 36, 24)
	if box == "" {
		t.Fatal("no key stage")
	}
	s := ansi.Strip(box)
	if strings.Contains(s, "Bind this chat") || strings.Contains(s, "Your Snow connection") {
		t.Fatalf("a narrow key stage drew the offer:\n%s", s)
	}
	if !strings.Contains(s, "key ") {
		t.Fatalf("a narrow key stage lost its key field:\n%s", s)
	}
}

// TestStatusNamesRoute: each direct provider rule gives its label. The Claude
// Code row names its route and state for both routes, and unknown never reads
// as signed out.
func TestStatusNamesRoute(t *testing.T) {
	t.Run("direct providers", func(t *testing.T) {
		tests := []struct {
			name string
			p    api.ProviderAuth
			want string
		}{
			{"no key needed", api.ProviderAuth{Name: "local", NoKey: true}, "no key needed"},
			{"error", api.ProviderAuth{Name: "bad", Err: "denied"}, "error"},
			{"saved source", api.ProviderAuth{Name: "a", Source: "OS credential store"}, "API key, saved"},
			{"saved connected", api.ProviderAuth{Name: "b", Connected: true}, "API key, saved"},
			{"none", api.ProviderAuth{Name: "c"}, "API key, none"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := status(tt.p); got != tt.want {
					t.Fatalf("status(%+v) = %q, want %q", tt.p, got, tt.want)
				}
			})
		}
	})

	for _, auth := range []string{"subscription", "api-key"} {
		route := "Claude plan"
		if auth == "api-key" {
			route = "API key"
		}
		noKey := "signed out"
		if auth == "api-key" {
			noKey = "none"
		}
		tests := []struct {
			signIn string
			want   string
		}{
			{api.RuntimeStatusSignedIn, route + ", signed in"},
			{api.RuntimeStatusSignedOut, route + ", " + noKey},
			{api.RuntimeStatusKeySaved, route + ", saved"},
			{api.RuntimeStatusBlocked, route + ", blocked"},
			{api.RuntimeStatusUnknown, route + ", not checked"},
			{"", "subscription or API key"},
		}
		for _, tt := range tests {
			t.Run(route+" "+tt.signIn, func(t *testing.T) {
				p := api.ProviderAuth{Name: "claude-code", Runtime: "claude-code",
					SignIn: tt.signIn, SignInAuth: auth}
				if got := status(p); got != tt.want {
					t.Fatalf("status(%+v) = %q, want %q", p, got, tt.want)
				}
				if tt.signIn == api.RuntimeStatusUnknown && strings.Contains(status(p), "signed out") {
					t.Fatalf("unknown reads as signed out: %q", status(p))
				}
			})
		}
	}
}

// TestBindRowClick: a click on the bind row returns Runtime.
func TestBindRowClick(t *testing.T) {
	th := theme.Default()
	m := bindOpen(t)
	l, ok := m.layout(th, 80, 24)
	if !ok || l.bindY == 0 {
		t.Fatal("the key stage has no bind row")
	}
	if got := m.Click(th, 80, 24, l.x+3, l.bindY); got != Runtime {
		t.Fatalf("click on the bind row = %v, want Runtime", got)
	}
}
