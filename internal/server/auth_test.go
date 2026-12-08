package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	"github.com/emmyfong/snow/internal/apitest"
	"github.com/emmyfong/snow/internal/clauderuntime"
	"github.com/emmyfong/snow/internal/convstore"
	"github.com/emmyfong/snow/internal/credential"
	"github.com/emmyfong/snow/internal/provider"
	"github.com/emmyfong/snow/internal/provider/openai"
	"github.com/emmyfong/snow/internal/provider/providertest"
	"github.com/emmyfong/snow/internal/signin"
	"github.com/emmyfong/snow/internal/tool"
	"github.com/emmyfong/snow/pkg/api"
)

// authKey is the key the fake provider accepts in the auth tests.
const authKey = "sk-good-SECRET"

// authOptions returns test options with an auth service that checks keys
// against a fake API and saves them in a temporary folder, that key folder,
// and the conversation folder.
func authOptions(t *testing.T) (Options, *providertest.KeyServer, string, string) {
	t.Helper()
	keyring.MockInit()
	t.Setenv("ANTHROPIC_API_KEY", "")
	t.Setenv("OPENAI_API_KEY", "")
	srv := providertest.NewKeyServer(t, authKey)
	dir := t.TempDir()
	ps := signin.ProvidersAt(signin.BaseURLs{Anthropic: srv.URL, OpenAI: srv.URL})
	convDir := filepath.Join(t.TempDir(), "conversations")
	store, err := convstore.Open(convDir)
	if err != nil {
		t.Fatal(err)
	}
	reg := provider.NewRegistry()
	if err := reg.Register(providertest.New("fake")); err != nil {
		t.Fatal(err)
	}
	opts := testOptions()
	opts.Chat = &ChatOptions{
		Store: store, Providers: reg, Tools: tool.NewRegistry(),
		DefaultModel: chatModel,
		Auth:         signin.NewAuth(ps, dir),
	}
	return opts, srv, dir, convDir
}

// waitAuth waits for a message that ok accepts.
func waitAuth(t *testing.T, c *apitest.Client, what string, ok func(api.Message) bool) api.Message {
	t.Helper()
	deadline := time.Now().Add(apitest.Wait)
	for time.Now().Before(deadline) {
		m, err := c.Next(100 * time.Millisecond)
		if err != nil && !errors.Is(err, apitest.ErrTimeout) {
			t.Fatalf("waiting for %s: %v", what, err)
		}
		if m != nil && ok(m) {
			return m
		}
	}
	t.Fatalf("no %s", what)
	return nil
}

// TestAuthList: the list names every provider and says when a key is saved.
func TestAuthList(t *testing.T) {
	opts, _, _, _ := authOptions(t)
	s := New(opts)
	t.Cleanup(s.Close)
	c := connect(t, s, 80, 24)

	c.Send(&api.AuthListRequest{})
	m := waitAuth(t, c, "the provider list", func(api.Message) bool { return true })
	list, ok := m.(*api.AuthList)
	if !ok || len(list.Providers) != 2 {
		t.Fatalf("first reply %#v, want an AuthList with two providers", m)
	}
	if p := list.Providers[0]; p.Name != "anthropic" || p.Title == "" || p.KeyURL == "" || p.Connected {
		t.Fatalf("anthropic %+v, want a disconnected provider with a key page", p)
	}
}

// claudeCodeOptions returns auth options that also have a runtime, so the
// login list carries the Claude Code row.
func claudeCodeOptions(t *testing.T) Options {
	t.Helper()
	opts, _, _, _ := authOptions(t)
	opts.Chat.Runtime = runtimeOptions(t, "conversation")
	return opts
}

// claudeCodeRow asks for the provider list and returns its Claude Code row.
func claudeCodeRow(t *testing.T, c *apitest.Client) api.ProviderAuth {
	t.Helper()
	c.Send(&api.AuthListRequest{})
	m := waitAuth(t, c, "the provider list", func(m api.Message) bool {
		l, ok := m.(*api.AuthList)
		return ok && len(l.Providers) > 0 && l.Providers[0].Runtime == "claude-code"
	})
	return m.(*api.AuthList).Providers[0]
}

func seedClaudeCodeState(t *testing.T, s *Server, id, status string, at time.Time) {
	t.Helper()
	s.call(func(st *state) {
		if st.runtimeSignIn == nil {
			st.runtimeSignIn = map[string]signInCheck{}
		}
		st.runtimeSignIn[id] = signInCheck{status: status, at: at}
	})
}

// TestAuthListShowsClaudeCodeState: the Claude Code row carries the stored
// state, its route, and the time. It stays disconnected.
func TestAuthListShowsClaudeCodeState(t *testing.T) {
	opts := claudeCodeOptions(t)
	connection, err := clauderuntime.CreateConnection(opts.Chat.Runtime.Root, "", clauderuntime.Subscription)
	if err != nil {
		t.Fatal(err)
	}
	s := New(opts)
	t.Cleanup(s.Close)
	at := time.Now().Add(-time.Minute)
	seedClaudeCodeState(t, s, connection.ID, api.RuntimeStatusSignedIn, at)
	c := connect(t, s, 80, 24)

	row := claudeCodeRow(t, c)
	if row.SignIn != api.RuntimeStatusSignedIn || row.SignInAuth != "subscription" ||
		row.SignInAt.UnixNano() != at.UnixNano() || row.Connected {
		t.Fatalf("Claude Code row %+v, want the stored signed-in subscription state", row)
	}
}

// TestAuthListPrefersSignedInConnection: the row shows the first signed-in
// connection, not the first connection.
func TestAuthListPrefersSignedInConnection(t *testing.T) {
	opts := claudeCodeOptions(t)
	one, err := clauderuntime.CreateConnection(opts.Chat.Runtime.Root, "", clauderuntime.Subscription)
	if err != nil {
		t.Fatal(err)
	}
	two, err := clauderuntime.CreateConnection(opts.Chat.Runtime.Root, "", clauderuntime.Subscription)
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{one.ID, two.ID}
	slices.Sort(ids)
	signedOutAt := time.Now().Add(-2 * time.Minute)
	signedInAt := time.Now().Add(-time.Minute)
	s := New(opts)
	t.Cleanup(s.Close)
	seedClaudeCodeState(t, s, ids[0], api.RuntimeStatusSignedOut, signedOutAt)
	seedClaudeCodeState(t, s, ids[1], api.RuntimeStatusSignedIn, signedInAt)
	c := connect(t, s, 80, 24)

	row := claudeCodeRow(t, c)
	if row.SignIn != api.RuntimeStatusSignedIn || row.SignInAt.UnixNano() != signedInAt.UnixNano() {
		t.Fatalf("Claude Code row %+v, want the second connection's signed-in state", row)
	}
}

// TestAuthListFirstStateWhenNoneSignedIn: with no signed-in connection, the
// row shows the first connection's state. With no stored result, it is empty.
func TestAuthListFirstStateWhenNoneSignedIn(t *testing.T) {
	opts := claudeCodeOptions(t)
	one, err := clauderuntime.CreateConnection(opts.Chat.Runtime.Root, "", clauderuntime.Subscription)
	if err != nil {
		t.Fatal(err)
	}
	two, err := clauderuntime.CreateConnection(opts.Chat.Runtime.Root, "", clauderuntime.APIKey)
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{one.ID, two.ID}
	slices.Sort(ids)
	firstAt := time.Now().Add(-2 * time.Minute)
	laterAt := time.Now().Add(-time.Minute)
	s := New(opts)
	t.Cleanup(s.Close)
	seedClaudeCodeState(t, s, ids[0], api.RuntimeStatusSignedOut, firstAt)
	seedClaudeCodeState(t, s, ids[1], api.RuntimeStatusKeySaved, laterAt)
	c := connect(t, s, 80, 24)

	wantAuth := "subscription"
	if ids[0] == two.ID {
		wantAuth = "api-key"
	}
	row := claudeCodeRow(t, c)
	if row.SignIn != api.RuntimeStatusSignedOut || row.SignInAuth != wantAuth ||
		row.SignInAt.UnixNano() != firstAt.UnixNano() {
		t.Fatalf("Claude Code row %+v, want the first connection's state", row)
	}

	s.call(func(st *state) { delete(st.runtimeSignIn, ids[0]); delete(st.runtimeSignIn, ids[1]) })
	row = claudeCodeRow(t, c)
	if row.SignIn != "" || !row.SignInAt.IsZero() {
		t.Fatalf("Claude Code row %+v, want no state when nothing is stored", row)
	}
}

// TestLoginChecksKeyBeforeSave: a rejected key answers with an error, stays
// out of the store, and the next list still shows the provider without a key.
func TestLoginChecksKeyBeforeSave(t *testing.T) {
	opts, srv, dir, _ := authOptions(t)
	s := New(opts)
	t.Cleanup(s.Close)
	c := connect(t, s, 80, 24)

	c.Send(&api.LoginRequest{Provider: "anthropic", Key: "sk-bad-SECRET"})
	m := waitAuth(t, c, "the rejected key", func(m api.Message) bool { return m.Type() == api.TypeError })
	e, ok := m.(*api.Error)
	if !ok || e.Code != api.CodeAuthFailed || !strings.Contains(e.Message, "did not accept the key") {
		t.Fatalf("reply %#v, want an auth failure that names the rejection", m)
	}
	if n := srv.Requests(); n != 1 {
		t.Fatalf("provider requests = %d, want the key checked once", n)
	}
	if _, _, err := credential.New(dir, nil).Get("anthropic"); !errors.Is(err, credential.ErrNoKey) {
		t.Fatalf("Get after a rejected key: %v, want no key", err)
	}

	c.Send(&api.AuthListRequest{})
	m = waitAuth(t, c, "the provider list after a rejection", func(m api.Message) bool {
		l, ok := m.(*api.AuthList)
		return ok && len(l.Providers) == 2
	})
	if l := m.(*api.AuthList); l.Providers[0].Connected {
		t.Fatalf("provider %+v is connected after a rejected key", l.Providers[0])
	}
}

// TestLogin: an accepted key is saved, the reply says where, and a fresh
// list reports the key.
func TestLogin(t *testing.T) {
	opts, _, dir, _ := authOptions(t)
	s := New(opts)
	t.Cleanup(s.Close)
	c := connect(t, s, 80, 24)

	c.Send(&api.LoginRequest{Provider: "anthropic", Key: authKey})
	m := waitAuth(t, c, "the login result", func(m api.Message) bool { return m.Type() == api.TypeLogin })
	login, ok := m.(*api.Login)
	if !ok || login.Provider != "anthropic" || login.Source != "OS credential store" || login.Shadowed {
		t.Fatalf("reply %#v, want a saved key in the OS store", m)
	}
	m = waitAuth(t, c, "the fresh provider list", func(m api.Message) bool { return m.Type() == api.TypeAuthList })
	if p := m.(*api.AuthList).Providers[0]; !p.Connected || p.Source != "OS credential store" {
		t.Fatalf("provider %+v, want a connected key from the OS store", p)
	}
	k, src, err := credential.New(dir, nil).Get("anthropic")
	if err != nil || k.Reveal() != authKey || src != credential.SourceOS {
		t.Fatalf("saved key = %q from %v, error %v; want %q in the OS store", k, src, err, authKey)
	}
}

// TestLoginNetworkError: a check that cannot run saves nothing and says so.
func TestLoginNetworkError(t *testing.T) {
	opts, srv, dir, _ := authOptions(t)
	srv.Close()
	s := New(opts)
	t.Cleanup(s.Close)
	c := connect(t, s, 80, 24)

	c.Send(&api.LoginRequest{Provider: "anthropic", Key: authKey})
	m := waitAuth(t, c, "the failed check", func(m api.Message) bool { return m.Type() == api.TypeError })
	e, ok := m.(*api.Error)
	if !ok || e.Code != api.CodeAuthFailed || !strings.Contains(e.Message, "could not check the key") {
		t.Fatalf("reply %#v, want a check failure", m)
	}
	if _, _, err := credential.New(dir, nil).Get("anthropic"); !errors.Is(err, credential.ErrNoKey) {
		t.Fatalf("Get after a failed check: %v, want no key", err)
	}
}

// TestLogout: the saved key is removed, and a fresh list says so.
func TestLogout(t *testing.T) {
	opts, _, dir, _ := authOptions(t)
	s := New(opts)
	t.Cleanup(s.Close)
	c := connect(t, s, 80, 24)

	c.Send(&api.LoginRequest{Provider: "anthropic", Key: authKey})
	waitAuth(t, c, "the login result", func(m api.Message) bool { return m.Type() == api.TypeLogin })
	// The login's own key list follows its result. Logging out before it
	// arrives would make the two read and delete the key store at once.
	waitAuth(t, c, "the list after login", func(m api.Message) bool { return m.Type() == api.TypeAuthList })
	c.Send(&api.LogoutRequest{Provider: "anthropic"})
	m := waitAuth(t, c, "the logout result", func(m api.Message) bool { return m.Type() == api.TypeLogout })
	if out := m.(*api.Logout); out.Provider != "anthropic" {
		t.Fatalf("logout reply %+v", out)
	}
	m = waitAuth(t, c, "the fresh provider list", func(m api.Message) bool {
		l, ok := m.(*api.AuthList)
		return ok && len(l.Providers) == 2
	})
	if p := m.(*api.AuthList).Providers[0]; p.Connected || p.Source != "" {
		t.Fatalf("provider %+v is still connected after logout", p)
	}
	if _, _, err := credential.New(dir, nil).Get("anthropic"); !errors.Is(err, credential.ErrNoKey) {
		t.Fatalf("Get after logout: %v, want no key", err)
	}
}

// TestLogoutEnvironment: a key from the environment cannot be removed, and
// the error names the variable.
func TestLogoutEnvironment(t *testing.T) {
	opts, _, _, _ := authOptions(t)
	s := New(opts)
	t.Cleanup(s.Close)
	c := connect(t, s, 80, 24)
	t.Setenv("ANTHROPIC_API_KEY", authKey)

	c.Send(&api.LogoutRequest{Provider: "anthropic"})
	m := waitAuth(t, c, "the refused logout", func(m api.Message) bool { return m.Type() == api.TypeError })
	e, ok := m.(*api.Error)
	if !ok || e.Code != api.CodeAuthFailed || !strings.Contains(e.Message, "ANTHROPIC_API_KEY") {
		t.Fatalf("reply %#v, want an environment-key failure", m)
	}
}

// TestAuthNotSetUp: a server without an auth service refuses auth requests.
func TestAuthNotSetUp(t *testing.T) {
	s := newTestServer(t)
	c := connect(t, s, 80, 24)
	c.Send(&api.AuthListRequest{})
	m := waitAuth(t, c, "the refusal", func(m api.Message) bool { return m.Type() == api.TypeError })
	if e := m.(*api.Error); e.Code != api.CodeCommandFailed || !strings.Contains(e.Message, ErrNoAuth.Error()) {
		t.Fatalf("reply %+v, want ErrNoAuth", e)
	}
}

// lockedBuffer is a bytes.Buffer that goroutines may write at once.
type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

// TestKeyNotLogged: a login key reaches the provider but never the log, a
// conversation file, or a client, whether the provider accepts it or not.
func TestKeyNotLogged(t *testing.T) {
	for _, tt := range []struct {
		name, key string
		reply     func(api.Message) bool
	}{
		{"accepted", authKey, func(m api.Message) bool { return m.Type() == api.TypeLogin }},
		{"rejected", "sk-ant-rejected-key-0123456789", func(m api.Message) bool {
			e, ok := m.(*api.Error)
			return ok && e.Code == api.CodeAuthFailed
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			opts, srv, _, convDir := authOptions(t)
			logs := &lockedBuffer{}
			opts.Log = slog.New(slog.NewTextHandler(logs, nil))
			s := New(opts)
			t.Cleanup(s.Close)
			c := connect(t, s, 80, 24)
			openChat(t, c)

			c.Send(&api.LoginRequest{Provider: "anthropic", Key: tt.key})
			waitAuth(t, c, "the login reply", tt.reply)

			// Every message the client gets must be free of the key.
			deadline := time.Now().Add(500 * time.Millisecond)
			for time.Now().Before(deadline) {
				m, err := c.Next(50 * time.Millisecond)
				if errors.Is(err, apitest.ErrTimeout) {
					continue
				}
				if err != nil {
					break
				}
				b, err := json.Marshal(m)
				if err != nil {
					t.Fatal(err)
				}
				if bytes.Contains(b, []byte(tt.key)) {
					t.Fatalf("a %T to the client holds the key: %s", m, b)
				}
			}
			if got := logs.String(); strings.Contains(got, tt.key) {
				t.Fatalf("the server log holds the key:\n%s", got)
			}
			files := 0
			if err := filepath.WalkDir(convDir, func(path string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return err
				}
				files++
				b, err := os.ReadFile(path)
				if err != nil {
					return err
				}
				if bytes.Contains(b, []byte(tt.key)) {
					t.Fatalf("%s holds the key", path)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if files == 0 {
				t.Fatal("the chat wrote no conversation file")
			}
			if n := srv.Requests(); n != 1 {
				t.Fatalf("provider requests = %d, want the key checked once", n)
			}
		})
	}
}

// TestAuthNoKeyProvider: a provider that takes no key is listed as
// connected with no key, and a login to it is refused with a reason.
func TestAuthNoKeyProvider(t *testing.T) {
	opts, srv, dir, _ := authOptions(t)
	ps := append(signin.ProvidersAt(signin.BaseURLs{Anthropic: srv.URL, OpenAI: srv.URL}),
		signin.Endpoints([]openai.Compat{{Name: "local", BaseURL: srv.URL, NoKey: true}})...)
	opts.Chat.Auth = signin.NewAuth(ps, dir)
	s := New(opts)
	t.Cleanup(s.Close)
	c := connect(t, s, 80, 24)

	c.Send(&api.AuthListRequest{})
	m := waitAuth(t, c, "the list", func(m api.Message) bool { return m.Type() == api.TypeAuthList })
	list := m.(*api.AuthList)
	var local *api.ProviderAuth
	for i := range list.Providers {
		if list.Providers[i].Name == "local" {
			local = &list.Providers[i]
		}
	}
	if local == nil || !local.NoKey || !local.Connected || local.Source != "" {
		t.Fatalf("local in the list: %+v", local)
	}

	c.Send(&api.LoginRequest{Provider: "local", Key: "sk-any-SECRET"})
	m = waitAuth(t, c, "the refusal", func(m api.Message) bool { return m.Type() == api.TypeError })
	if e := m.(*api.Error); e.Code != api.CodeAuthFailed || !strings.Contains(e.Message, signin.ErrNoKeyNeeded.Error()) || strings.Contains(e.Message, "SECRET") {
		t.Fatalf("login to local: %+v", e)
	}
	if n := srv.Requests(); n != 0 {
		t.Fatalf("%d requests; a key for a provider with none must go nowhere", n)
	}
}
