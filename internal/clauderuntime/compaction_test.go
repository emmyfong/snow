package clauderuntime

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/emmyfong/snow/internal/convstore"
	"github.com/emmyfong/snow/pkg/api"
)

const automaticCompactionTurn = 20

func TestRuntimeCompactSupported(t *testing.T) {
	h := newConversationHarness(t, "conversation-compact")
	sendCompactionTurn(t, h, 1, "Keep the original request")
	sendConversation(t, h.c, api.ChatInput{Kind: api.ChatInputCompact})
	compactEvent(t, h, api.CompactStarted)
	event := compactEvent(t, h, api.CompactCompleted)
	if event.ID != "compact-manual-1" || event.Trigger != api.CompactManual ||
		event.PreTokens == nil || *event.PreTokens != 2345 {
		t.Fatalf("manual compaction = %+v", event)
	}
	got := h.c.Snapshot()
	if got.Compacting || got.Running || got.Turn != 1 ||
		got.Runtime.Session != "backend-session" || h.starts.Load() != 1 {
		t.Fatalf("compaction changed the turn, process, or runtime session: %+v", got)
	}
}

func TestRuntimeCompactUnsupported(t *testing.T) {
	h := newConversationHarness(t, "conversation-fast")
	if err := h.c.Input(api.ChatInput{Kind: api.ChatInputCompact}); !errors.Is(err, ErrControl) {
		t.Fatalf("compact before a conversation = %v, want control refusal", err)
	}
	if h.starts.Load() != 0 {
		t.Fatal("compaction started a runtime with no session")
	}
	sendCompactionTurn(t, h, 1, "first request")
	if err := h.c.Input(api.ChatInput{Kind: api.ChatInputCompact}); !errors.Is(err, ErrControl) ||
		!strings.Contains(err.Error(), "does not advertise /compact") {
		t.Fatalf("unsupported compact = %v", err)
	}
	got := h.c.Snapshot()
	if got.Compacting || got.Running || got.Turn != 1 {
		t.Fatalf("unsupported compaction changed conversation state: %+v", got)
	}
}

func TestRuntimeCompactResultWithoutBoundary(t *testing.T) {
	for _, tt := range []struct {
		mode, status, message string
	}{
		{"conversation-compact-short", api.CompactSkipped, "Not enough messages to compact."},
		{"conversation-compact-error", api.CompactFailed, "Could not compact."},
	} {
		t.Run(tt.status, func(t *testing.T) {
			h := newConversationHarness(t, tt.mode)
			sendCompactionTurn(t, h, 1, "first request")
			sendConversation(t, h.c, api.ChatInput{Kind: api.ChatInputCompact})
			event := compactEvent(t, h, tt.status)
			if event.Detail != tt.message || event.ID != "" {
				t.Fatalf("compaction outcome = %+v", event)
			}
			if got := h.c.Snapshot(); got.Running || got.Compacting || got.Turn != 1 {
				t.Fatalf("compaction outcome changed the user turn or kept running: %+v", got)
			}
			sendCompactionTurn(t, h, 2, "follow-up")
		})
	}
}

func TestManualCompactionKeepsObservedBoundary(t *testing.T) {
	for _, tt := range []struct {
		mode, state, detail string
	}{
		{"conversation-compact-boundary-error", api.ChatStateIdle, "returned an error"},
		{"conversation-compact-boundary-exit", api.ChatStateStopped, "stopped before returning a final result"},
	} {
		t.Run(tt.state, func(t *testing.T) {
			h := newConversationHarness(t, tt.mode)
			sendCompactionTurn(t, h, 1, "Keep the original request")
			sendConversation(t, h.c, api.ChatInput{Kind: api.ChatInputCompact})
			event := compactEvent(t, h, api.CompactCompleted)
			if event.ID != "compact-manual-1" || event.Trigger != api.CompactManual ||
				event.PreTokens == nil || *event.PreTokens != 2345 || !strings.Contains(event.Detail, tt.detail) {
				t.Fatalf("observed compaction lost its boundary or the later error: %+v", event)
			}
			waitConversation(t, h.c, func(s api.ChatSnapshot) bool {
				return s.Turn == 1 && !s.Running && !s.Compacting && s.State == tt.state
			})
			if err := h.c.Close(); err != nil {
				t.Fatal(err)
			}
			for len(h.events) > 0 {
				if event := <-h.events; event.Kind == api.ChatEventCompaction {
					t.Fatalf("extra compaction event: %+v", event.Compaction)
				}
			}
		})
	}
}

func TestCompactKeepsTaskDecisions(t *testing.T) {
	h := newConversationHarness(t, "conversation-compact")
	sendCompactionTurn(t, h, 1, "Implement the export.")
	question := openCompactionQuestion(t, h)
	if err := h.c.Input(api.ChatInput{Kind: api.ChatInputCompact}); !errors.Is(err, ErrControl) {
		t.Fatalf("manual compact during question = %v, want control refusal", err)
	}
	requirePendingCompactionQuestion(t, h, question, 2)
	answerCompactionQuestion(t, h, question, 2)
	sendConversation(t, h.c, api.ChatInput{Kind: api.ChatInputCompact})
	compactEvent(t, h, api.CompactCompleted)
	requireCompactionContinuity(t, h, 2)
}

func TestAutomaticCompactionEvent(t *testing.T) {
	h, question := beginAutomaticCompaction(t)
	event := compactEvent(t, h, api.CompactCompleted)
	if event.ID != "compact-auto-1" || event.Trigger != api.CompactAuto ||
		event.PreTokens == nil || *event.PreTokens != 3456 {
		t.Fatalf("automatic compaction = %+v", event)
	}
	answerCompactionQuestion(t, h, question, automaticCompactionTurn)
	snapshot := requireCompactionContinuity(t, h, automaticCompactionTurn)
	boundaries := 0
	for _, entry := range snapshot.Entries {
		if entry.Kind == api.ChatEntryCompaction {
			boundaries++
		}
	}
	if boundaries != 1 {
		t.Fatalf("replayed %d compaction boundaries, want 1", boundaries)
	}
}

func TestCompactionWithoutPreHook(t *testing.T) {
	h, question := beginAutomaticCompaction(t)
	compactEvent(t, h, api.CompactCompleted)
	requirePendingCompactionQuestion(t, h, question, automaticCompactionTurn)
	answerCompactionQuestion(t, h, question, automaticCompactionTurn)
	requireCompactionContinuity(t, h, automaticCompactionTurn)
}

func requirePendingCompactionQuestion(t *testing.T, h *conversationHarness, question *api.ChatQuestion, turn int) {
	t.Helper()
	got := waitConversation(t, h.c, func(_ api.ChatSnapshot) bool {
		loaded, err := h.store.Load(h.c.ID())
		if err != nil {
			return false
		}
		task := loaded.LastTaskState()
		return task != nil && task.Intent == "Implement the export." && task.Turns == turn &&
			len(task.Pending) == 1 && task.Pending[0] == "Which format?"
	})
	if !got.Running || got.Compacting || got.Question == nil || got.Question.ID != question.ID {
		t.Fatalf("compaction changed the open question or running state: %+v", got)
	}
}

func beginAutomaticCompaction(t *testing.T) (*conversationHarness, *api.ChatQuestion) {
	t.Helper()
	h := newConversationHarness(t, "conversation-compact-auto")
	sendCompactionTurn(t, h, 1, "Implement the export.")
	for turn := 2; turn < automaticCompactionTurn; turn++ {
		sendCompactionTurn(t, h, turn, fmt.Sprintf("Review export requirement %d.", turn))
	}
	return h, openCompactionQuestion(t, h)
}

func openCompactionQuestion(t *testing.T, h *conversationHarness) *api.ChatQuestion {
	t.Helper()
	sendConversation(t, h.c, api.ChatInput{Kind: api.ChatInputMessage, Text: "Correction: export JSON."})
	snapshot := waitConversation(t, h.c, func(s api.ChatSnapshot) bool { return s.Question != nil })
	return snapshot.Question
}

func answerCompactionQuestion(t *testing.T, h *conversationHarness, question *api.ChatQuestion, turn int) {
	t.Helper()
	sendConversation(t, h.c, api.ChatInput{Kind: api.ChatInputReply, ID: question.ID, Picked: []string{"JSON"}})
	waitConversation(t, h.c, func(s api.ChatSnapshot) bool {
		return s.Turn == turn && !s.Running && s.State == api.ChatStateIdle
	})
}

func requireCompactionContinuity(t *testing.T, h *conversationHarness, turns int) api.ChatSnapshot {
	t.Helper()
	if err := h.c.Close(); err != nil {
		t.Fatal(err)
	}
	loaded, err := h.store.Load(h.c.ID())
	if err != nil {
		t.Fatal(err)
	}
	task := loaded.LastTaskState()
	if task == nil || task.Intent != "Implement the export." || task.Turns != turns || task.Outcome != api.ChatEndDone {
		t.Fatalf("saved task = %+v, want the original intent and %d turns", task, turns)
	}
	var users []string
	var answerSaved bool
	snapshot := api.ChatSnapshot{Pane: 1}
	for _, record := range loaded.Records {
		if record, ok := record.(*convstore.RuntimeEvent); ok {
			var event api.ChatEvent
			if err := json.Unmarshal(record.Display, &event); err != nil {
				t.Fatal(err)
			}
			snapshot.Apply(&event)
		}
	}
	for _, entry := range snapshot.Entries {
		if entry.Kind == api.ChatEntryUser {
			users = append(users, entry.Text)
		}
		if entry.Kind == api.ChatEntryAnswer && entry.Text == "Which format?\nJSON" {
			answerSaved = true
		}
	}
	if len(users) != turns || users[0] != "Implement the export." || users[turns-1] != "Correction: export JSON." {
		t.Fatalf("replayed user messages = %q", users)
	}
	if !answerSaved {
		t.Fatal("the compaction question's answer was not replayed")
	}
	return snapshot
}

func sendCompactionTurn(t *testing.T, h *conversationHarness, turn int, prompt string) {
	t.Helper()
	sendConversation(t, h.c, api.ChatInput{Kind: api.ChatInputMessage, Text: prompt})
	waitConversation(t, h.c, func(s api.ChatSnapshot) bool {
		return s.Turn == turn && !s.Running && s.State == api.ChatStateIdle
	})
}

func compactEvent(t *testing.T, h *conversationHarness, status string) *api.ChatCompaction {
	t.Helper()
	timer := time.NewTimer(10 * time.Second)
	defer timer.Stop()
	for {
		select {
		case event := <-h.events:
			if event.Kind == api.ChatEventCompaction && event.Compaction.Status == status {
				return event.Compaction
			}
		case <-timer.C:
			t.Fatalf("no compaction event with status %q; snapshot %+v", status, h.c.Snapshot())
		}
	}
}
