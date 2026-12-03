package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/emmyfong/snow/internal/convstore"
	"github.com/emmyfong/snow/internal/credential"
	"github.com/emmyfong/snow/pkg/api"
	"github.com/zalando/go-keyring"
)

func TestRuntimeRunSurvivesDetach(t *testing.T) {
	gate := filepath.Join(t.TempDir(), "run")
	t.Setenv("SNOW_TEST_RUN_GATE", gate)
	log := useFixtureLog(t)
	options, _, _ := chatOptions(t)
	options.Chat.Runtime = runtimeOptions(t, "conversation-gated")
	server := New(options)
	t.Cleanup(server.Close)
	client := connect(t, server, 100, 30)
	home := connect(t, server, 100, 30)
	pane := openChat(t, client)
	started := useTestRuntime(t, server, client, pane)
	chatInputOf(client, pane, api.ChatInputMessage, func(in *api.ChatInput) { in.Text = "keep working" })
	eventually(t, "runtime fixture to hold the turn", func() bool {
		_, err := os.Stat(gate + ".entered")
		return err == nil
	})
	nextList(t, home, func(list *api.SessionList) bool {
		return len(list.Sessions) == 1 && list.Sessions[0].RunningClaudeChats == 1
	})
	client.Send(&api.Detach{})
	nextList(t, client, func(list *api.SessionList) bool { return hasSession(list, "work", 0) })
	attached := connect(t, server, 100, 30)
	attached.Send(&api.Attach{Session: "work"})
	snapshot := attached.WaitChat(pane, func(s *api.ChatSnapshot) bool { return s.Running })
	if snapshot.Conversation != started.Conversation || snapshot.Turn != 1 {
		t.Fatalf("reattached chat state %+v", snapshot)
	}
	infos := server.Sessions()
	if len(infos) != 1 || infos[0].RunningClaudeChats != 1 {
		t.Fatalf("running Claude chat count %+v", infos)
	}
	if starts := strings.Count(strings.Join(readFixtureLog(t, log), "\n"), "chat config="); starts != 1 {
		t.Fatalf("detach started %d runtime processes, want one", starts)
	}
	if err := os.WriteFile(gate, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	done := attached.WaitChat(pane, func(s *api.ChatSnapshot) bool { return s.Turn == 1 && !s.Running && s.State == api.ChatStateIdle })
	if done.Conversation != started.Conversation {
		t.Fatalf("run moved to another conversation: %+v", done)
	}
	nextList(t, home, func(list *api.SessionList) bool {
		return len(list.Sessions) == 1 && list.Sessions[0].RunningClaudeChats == 0
	})
}

func TestRuntimeQuitStopsAndKeepsChat(t *testing.T) {
	mark := filepath.Join(t.TempDir(), "interrupted")
	t.Setenv("SNOW_TEST_INTERRUPT_MARK", mark)
	options, _, store := chatOptions(t)
	options.Chat.Runtime = runtimeOptions(t, "conversation-stop")
	server := New(options)
	t.Cleanup(server.Close)
	client := connect(t, server, 100, 30)
	pane := openChat(t, client)
	used := useTestRuntime(t, server, client, pane)
	chatInputOf(client, pane, api.ChatInputMessage, func(in *api.ChatInput) { in.Text = "finish safely" })
	client.WaitChat(pane, func(s *api.ChatSnapshot) bool { return s.Pending != nil })
	client.Send(&api.Shutdown{})
	select {
	case <-server.Done():
	case <-time.After(10 * time.Second):
		t.Fatal("server did not receive Shutdown in time")
	}
	server.Close()
	if _, err := os.Stat(mark); err != nil {
		t.Fatalf("quit returned before the runtime received a stop request: %v", err)
	}
	loaded, err := store.Load(used.Conversation)
	if err != nil {
		t.Fatal(err)
	}
	if session := loaded.LastRuntimeSession(); session == nil || session.Session != "backend-session" {
		t.Fatalf("saved runtime identity %+v", session)
	}
	if state := loaded.LastTaskState(); state == nil || state.Outcome != string(api.ChatEndInterrupted) {
		t.Fatalf("saved quit outcome %+v", state)
	}
}

func TestRuntimeConnectionLossLeavesSaved(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "lost")
	t.Setenv("SNOW_TEST_CONNECTION_LOSS", marker)
	log := useFixtureLog(t)
	options, _, store := chatOptions(t)
	options.Chat.Runtime = runtimeOptions(t, "conversation-connection-loss")
	server := New(options)
	t.Cleanup(server.Close)
	r := newRuntimeChat(t, server)
	id := r.create("subscription")
	r.use(id)
	chatInputOf(r.c, r.pane, api.ChatInputMessage, func(in *api.ChatInput) { in.Text = "recover after disconnect" })
	failed := r.c.WaitChat(r.pane, func(s *api.ChatSnapshot) bool {
		return s.Turn == 1 && !s.Running && s.State == api.ChatStateStopped
	})
	var loadedState *convstore.TaskState
	eventually(t, "failed task state to reach the conversation file", func() bool {
		loaded, err := store.Load(failed.Conversation)
		if err != nil {
			return false
		}
		loadedState = loaded.LastTaskState()
		return loadedState != nil && loadedState.Outcome == string(api.ChatEndFailed)
	})
	if state := loadedState; state == nil || state.Outcome != string(api.ChatEndFailed) {
		t.Fatalf("connection loss task state %+v", state)
	}
	var loadedSession *convstore.RuntimeSession
	eventually(t, "runtime session identity to reach the conversation file", func() bool {
		loaded, err := store.Load(failed.Conversation)
		if err != nil {
			return false
		}
		loadedSession = loaded.LastRuntimeSession()
		return loadedSession != nil && loadedSession.Session == "backend-session"
	})
	if session := loadedSession; session == nil || session.Session != "backend-session" {
		t.Fatalf("connection loss runtime session %+v", session)
	}
	lines := chatFixtureLines(readFixtureLog(t, log))
	if len(lines) != 1 {
		t.Fatalf("runtime restarted after connection loss: %q", lines)
	}
	chatInputOf(r.c, r.pane, api.ChatInputMessage, func(in *api.ChatInput) { in.Text = "resume explicitly" })
	done := r.c.WaitChat(r.pane, func(s *api.ChatSnapshot) bool { return s.Turn == 2 && !s.Running && s.State == api.ChatStateIdle })
	lines = chatFixtureLines(readFixtureLog(t, log))
	if len(lines) != 2 || !strings.Contains(lines[1], "--resume=backend-session") || done.Conversation != failed.Conversation {
		t.Fatalf("explicit resume did not reuse the saved runtime session: lines=%q chat=%+v", lines, done)
	}
}

func chatFixtureLines(lines []string) []string {
	var chats []string
	for _, line := range lines {
		if strings.HasPrefix(line, "chat ") {
			chats = append(chats, line)
		}
	}
	return chats
}

func TestTaskRecordNoCredentials(t *testing.T) {
	keyring.MockInit()
	const secret = "snow-test-task-record-secret"
	log := useFixtureLog(t)
	options, _, store := chatOptions(t)
	options.Chat.Runtime = runtimeOptions(t, "conversation-fast")
	options.Chat.Runtime.Keys = credential.New(t.TempDir(), nil)
	server := New(options)
	t.Cleanup(server.Close)
	r := newRuntimeChat(t, server)
	id := r.create("api-key")
	if response := r.do(api.RuntimeSaveKey, id, "", secret); response.State == "error" {
		t.Fatalf("save API key: %+v", response)
	}
	r.use(id)
	chatInputOf(r.c, r.pane, api.ChatInputMessage, func(in *api.ChatInput) { in.Text = "persist task state" })
	done := r.c.WaitChat(r.pane, func(s *api.ChatSnapshot) bool { return s.Turn == 1 && !s.Running && s.State == api.ChatStateIdle })
	// Idle can precede the recorder writes. Close drains both journal queues.
	server.Close()
	loaded, err := store.Load(done.Conversation)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.LastTaskState() == nil || loaded.LastRuntimeSession() == nil {
		t.Fatalf("task records did not load: task %+v, session %+v", loaded.LastTaskState(), loaded.LastRuntimeSession())
	}
	for _, record := range loaded.Records {
		switch record.(type) {
		case *convstore.TaskState, *convstore.RuntimeSession:
			data, err := json.Marshal(record)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(data), secret) {
				t.Fatalf("runtime API key was written to a task record: %s", data)
			}
		}
	}
	path, err := store.Path(done.Conversation)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), secret) {
		t.Fatal("runtime API key was written to the conversation file")
	}
	delivered := false
	for _, line := range readFixtureLog(t, log) {
		if strings.Contains(line, " key="+secret+" ") {
			delivered = true
		}
	}
	if !delivered {
		t.Fatal("runtime did not receive the API key, so the check proves nothing")
	}
}
