package server

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/emmyfong/snow/internal/apitest"
	"github.com/emmyfong/snow/internal/clauderuntime"
	"github.com/emmyfong/snow/internal/credential"
	"github.com/emmyfong/snow/internal/shell"
	"github.com/emmyfong/snow/pkg/api"
)

// newSignInServer starts a server whose connections use the fixture in mode,
// and a chat pane to send connection requests from.
func newSignInServer(t *testing.T, mode string) (*Server, *runtimeChat) {
	t.Helper()
	options, _, _ := chatOptions(t)
	options.Chat.Runtime = runtimeOptions(t, mode)
	server := New(options)
	t.Cleanup(server.Close)
	return server, newRuntimeChat(t, server)
}

func signInState(t *testing.T, s *Server, id string) (signInCheck, bool) {
	t.Helper()
	var check signInCheck
	var ok bool
	s.call(func(st *state) { check, ok = st.runtimeSignIn[id] })
	return check, ok
}

func seedSignIn(t *testing.T, s *Server, id string, check signInCheck) {
	t.Helper()
	s.call(func(st *state) {
		if st.runtimeSignIn == nil {
			st.runtimeSignIn = map[string]signInCheck{}
		}
		st.runtimeSignIn[id] = check
	})
}

func checkingSignIn(t *testing.T, s *Server, id string) bool {
	t.Helper()
	var running bool
	s.call(func(st *state) { running = st.runtimeChecking[id] })
	return running
}

func rowFor(response *api.RuntimeConnections, id string) (api.RuntimeConnection, bool) {
	for _, connection := range response.Connections {
		if connection.ID == id {
			return connection, true
		}
	}
	return api.RuntimeConnection{}, false
}

func waitForFile(t *testing.T, path, what string) {
	t.Helper()
	eventually(t, what, func() bool {
		_, err := os.Stat(path)
		return err == nil
	})
}

func runtimeReplyWithID(t *testing.T, c *apitest.Client, id string) *api.RuntimeConnections {
	t.Helper()
	for {
		response := runtimeReply(t, c)
		if response.RequestID == id {
			return response
		}
	}
}

func statusLines(t *testing.T, path string) int {
	t.Helper()
	n := 0
	for _, line := range readFixtureLog(t, path) {
		if strings.HasPrefix(line, "status ") {
			n++
		}
	}
	return n
}

// TestRuntimeListReadsCacheWithoutCheck: a fresh stored result answers a list
// at once, for pane 0 and for a chat pane. No check starts, and Ready comes
// from the live flag, not from the stored status.
func TestRuntimeListReadsCacheWithoutCheck(t *testing.T) {
	options, _, _ := chatOptions(t)
	var programRan atomic.Bool
	options.Chat.Runtime = runtimeOptions(t, "conversation")
	options.Chat.Runtime.Program = func(shell.Profile) (shell.Profile, error) {
		programRan.Store(true)
		return shell.Profile{}, errors.New("a fresh list started a check")
	}
	connection, err := clauderuntime.CreateConnection(options.Chat.Runtime.Root, "", clauderuntime.Subscription)
	if err != nil {
		t.Fatal(err)
	}
	server := New(options)
	t.Cleanup(server.Close)
	at := time.Now().Add(-time.Minute)
	seedSignIn(t, server, connection.ID, signInCheck{status: api.RuntimeStatusSignedIn, at: at})
	c := connect(t, server, 100, 30)
	pane := openChat(t, c)
	chat := c.WaitChat(pane, func(s *api.ChatSnapshot) bool { return s.Agent != "" })

	c.Send(&api.RuntimeRequest{RequestID: "home", Agent: api.AgentClaude, Action: api.RuntimeList, Folder: t.TempDir()})
	home := runtimeReplyWithID(t, c, "home")
	row, ok := rowFor(home, connection.ID)
	if !ok || row.Status != api.RuntimeStatusSignedIn || row.CheckedAt.UnixNano() != at.UnixNano() || row.Ready {
		t.Fatalf("home row %+v, want the stored signed-in state with no ready flag", row)
	}

	c.Send(&api.RuntimeRequest{RequestID: "chat", Pane: pane, Agent: chat.Agent, Action: api.RuntimeList})
	fromChat := runtimeReplyWithID(t, c, "chat")
	row, ok = rowFor(fromChat, connection.ID)
	if !ok || row.Status != api.RuntimeStatusSignedIn || row.CheckedAt.UnixNano() != at.UnixNano() || row.Ready {
		t.Fatalf("chat row %+v, want the stored signed-in state with no ready flag", row)
	}
	if programRan.Load() {
		t.Fatal("a fresh stored result did not stop a check")
	}
}

// TestRuntimeStatusStoresResult: a live status reply stores its result, and a
// later list carries it without starting a check.
func TestRuntimeStatusStoresResult(t *testing.T) {
	server, r := newSignInServer(t, "conversation")
	id := r.create("subscription")
	got := r.status(id)
	if got.Status != api.RuntimeStatusSignedIn {
		t.Fatalf("status %+v, want signed in", got)
	}
	eventually(t, "the status result stored", func() bool {
		check, ok := signInState(t, server, id)
		return ok && check.status == api.RuntimeStatusSignedIn
	})
	response := r.do(api.RuntimeList, "", "", "")
	row, ok := rowFor(response, id)
	if !ok || row.Status != api.RuntimeStatusSignedIn || row.CheckedAt.IsZero() {
		t.Fatalf("list row %+v, want the stored signed-in result", row)
	}
	if checkingSignIn(t, server, id) {
		t.Fatal("a list started a check with a stored result")
	}
}

// TestRuntimeStatusStaleResultDropped: a status check that starts before a
// logout and ends after it stores nothing. The logout result stays.
func TestRuntimeStatusStaleResultDropped(t *testing.T) {
	wait := filepath.Join(t.TempDir(), "status.wait")
	t.Setenv("SNOW_TEST_STATUS_WAIT", wait)
	server, r := newSignInServer(t, "status-block")
	id := r.create("subscription")
	marker := signedInMarker(server.opts.Chat.Runtime.Root, id)
	if err := os.MkdirAll(filepath.Dir(marker), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, []byte("yes"), 0o600); err != nil {
		t.Fatal(err)
	}

	r.c.Send(&api.RuntimeRequest{RequestID: "status", Pane: r.pane, Agent: r.agent, Action: api.RuntimeStatus, Connection: id})
	waitForFile(t, wait, "the status check")
	r.c.Send(&api.RuntimeRequest{RequestID: "logout", Pane: r.pane, Agent: r.agent, Action: api.RuntimeLogout, Connection: id})
	if logout := runtimeReplyWithID(t, r.c, "logout"); logout.State == "error" {
		t.Fatalf("logout: %+v", logout)
	}
	eventually(t, "the logout result stored", func() bool {
		check, ok := signInState(t, server, id)
		return ok && check.status == api.RuntimeStatusSignedOut
	})
	if err := os.WriteFile(wait+".release", []byte("go"), 0o600); err != nil {
		t.Fatal(err)
	}
	status := runtimeReplyWithID(t, r.c, "status")
	row, ok := rowFor(status, id)
	if !ok || row.Status != api.RuntimeStatusSignedIn {
		t.Fatalf("live status %+v, want the state the check saw before the logout", row)
	}
	time.Sleep(200 * time.Millisecond)
	if check, _ := signInState(t, server, id); check.status != api.RuntimeStatusSignedOut {
		t.Fatalf("stale status overwrote the logout result: %+v", check)
	}
}

// TestSignInStaleRefreshes: an old result answers the list at once, and one
// background check stores a new one.
func TestSignInStaleRefreshes(t *testing.T) {
	server, r := newSignInServer(t, "conversation")
	id := r.create("subscription")
	old := time.Now().Add(-signInMaxAge - time.Minute)
	seedSignIn(t, server, id, signInCheck{status: api.RuntimeStatusSignedOut, at: old})

	response := r.do(api.RuntimeList, "", "", "")
	row, ok := rowFor(response, id)
	if !ok || row.Status != api.RuntimeStatusSignedOut || row.CheckedAt.UnixNano() != old.UnixNano() {
		t.Fatalf("list row %+v, want the old signed-out result", row)
	}
	eventually(t, "the refreshed result stored", func() bool {
		check, ok := signInState(t, server, id)
		return ok && check.status == api.RuntimeStatusSignedIn && check.at.After(old)
	})
}

// TestSignInRefreshesAfterChange: a successful sign-in change stores a new
// result after the change returns.
func TestSignInRefreshesAfterChange(t *testing.T) {
	options, _, _ := chatOptions(t)
	options.Chat.Runtime = runtimeOptions(t, "conversation")
	options.Chat.Runtime.Keys = credential.New(t.TempDir(), nil)
	server := New(options)
	t.Cleanup(server.Close)
	r := newRuntimeChat(t, server)
	id := r.create("api-key")
	if response := r.do(api.RuntimeSaveKey, id, "", "sk-test-key"); response.State == "error" {
		t.Fatalf("save key: %+v", response)
	}
	eventually(t, "the saved key stored", func() bool {
		check, ok := signInState(t, server, id)
		return ok && check.status == api.RuntimeStatusKeySaved
	})
}

// TestSignInSingleFlight: two lists for one stale connection start one check.
func TestSignInSingleFlight(t *testing.T) {
	wait := filepath.Join(t.TempDir(), "status.wait")
	t.Setenv("SNOW_TEST_STATUS_WAIT", wait)
	log := useFixtureLog(t)
	server, r := newSignInServer(t, "status-block")
	id := r.create("subscription")
	old := time.Now().Add(-signInMaxAge - time.Minute)
	seedSignIn(t, server, id, signInCheck{status: api.RuntimeStatusSignedOut, at: old})

	r.do(api.RuntimeList, "", "", "")
	waitForFile(t, wait, "the first check")
	r.do(api.RuntimeList, "", "", "")
	if err := os.WriteFile(wait+".release", []byte("go"), 0o600); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the check result stored", func() bool {
		check, ok := signInState(t, server, id)
		return ok && check.at.After(old)
	})
	eventually(t, "the check flag cleared", func() bool { return !checkingSignIn(t, server, id) })
	if n := statusLines(t, log); n != 1 {
		t.Fatalf("%d sign-in checks, want 1", n)
	}
}

// TestSignInStaleResultDropped: a check that starts before a sign-in change
// does not store its result.
func TestSignInStaleResultDropped(t *testing.T) {
	wait := filepath.Join(t.TempDir(), "status.wait")
	t.Setenv("SNOW_TEST_STATUS_WAIT", wait)
	server, r := newSignInServer(t, "status-block")
	id := r.create("subscription")
	marker := signedInMarker(server.opts.Chat.Runtime.Root, id)
	if err := os.MkdirAll(filepath.Dir(marker), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, []byte("yes"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-signInMaxAge - time.Minute)
	seedSignIn(t, server, id, signInCheck{status: api.RuntimeStatusSignedOut, at: old})

	r.do(api.RuntimeList, "", "", "")
	waitForFile(t, wait, "the stale check")
	if logout := r.do(api.RuntimeLogout, id, "", ""); logout.State == "error" {
		t.Fatalf("logout: %+v", logout)
	}
	if err := os.WriteFile(wait+".release", []byte("go"), 0o600); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the stale check ends", func() bool { return !checkingSignIn(t, server, id) })
	time.Sleep(200 * time.Millisecond)
	if check, _ := signInState(t, server, id); check.status != api.RuntimeStatusSignedOut {
		t.Fatalf("stale check overwrote the stored result: %+v", check)
	}
}

// TestSignInRemovedWithConnection: removing a connection forgets its stored
// result and its check flag.
func TestSignInRemovedWithConnection(t *testing.T) {
	server, r := newSignInServer(t, "conversation")
	id := r.create("subscription")
	seedSignIn(t, server, id, signInCheck{status: api.RuntimeStatusSignedIn, at: time.Now()})
	server.call(func(st *state) {
		if st.runtimeChecking == nil {
			st.runtimeChecking = map[string]bool{}
		}
		st.runtimeChecking[id] = true
	})

	if response := r.do(api.RuntimeRemove, id, "", ""); response.State == "error" {
		t.Fatalf("remove: %+v", response)
	}
	if _, ok := signInState(t, server, id); ok {
		t.Fatal("the removed connection kept its stored result")
	}
	if checkingSignIn(t, server, id) {
		t.Fatal("the removed connection kept its check flag")
	}
}

func TestRuntimeLogoutReportsExitCode(t *testing.T) {
	_, r := newSignInServer(t, "logout-error")
	id := r.create("subscription")
	got := r.do(api.RuntimeLogout, id, "", "")
	if got.State != "error" || !strings.Contains(got.Message, "sign-out exited with code 7") {
		t.Fatalf("logout state %q, message %q", got.State, got.Message)
	}
}
