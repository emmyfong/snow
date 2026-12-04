package clauderuntime

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/emmyfong/snow/internal/convstore"
	"github.com/emmyfong/snow/pkg/api"
)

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

func TestCompactKeepsTaskDecisions(t *testing.T) {
	h := newConversationHarness(t, "conversation-compact")
	sendCompactionTurn(t, h, 1, "Implement the export.")
	sendCompactionTurn(t, h, 2, "Correction: export JSON.")
	sendConversation(t, h.c, api.ChatInput{Kind: api.ChatInputCompact})
	compactEvent(t, h, api.CompactCompleted)
	if err := h.c.Close(); err != nil {
		t.Fatal(err)
	}
	loaded, err := h.store.Load(h.c.ID())
	if err != nil {
		t.Fatal(err)
	}
	task := loaded.LastTaskState()
	if task == nil || task.Intent != "Implement the export." || task.Turns != 2 || task.Outcome != api.ChatEndDone {
		t.Fatalf("saved task = %+v, want the original intent and two turns", task)
	}
	var users []string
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
	}
	if got := strings.Join(users, "\n"); got != "Implement the export.\nCorrection: export JSON." {
		t.Fatalf("replayed user messages = %q", got)
	}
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
