package clauderuntime

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/emmyfong/snow/internal/convstore"
	"github.com/emmyfong/snow/pkg/api"
)

const compactCommand = "/compact"

func advertisesCompact(reply json.RawMessage) bool {
	var init struct {
		Commands []struct {
			Name string `json:"name"`
		} `json:"commands"`
	}
	if json.Unmarshal(reply, &init) != nil {
		return false
	}
	matches := 0
	for _, c := range init.Commands {
		if strings.TrimPrefix(c.Name, "/") == "compact" {
			matches++
		}
	}
	return matches == 1
}

func (s *conversationState) beginCompaction() error {
	if s.snapshot.Running || s.snapshot.Question != nil || s.snapshot.Pending != nil {
		return fmt.Errorf("%w: wait for the current run to finish before compacting", ErrControl)
	}
	session := s.snapshot.Runtime.Session
	if s.worker == nil || s.restart || session == "" {
		return fmt.Errorf("%w: start a Claude Code chat before compacting its context", ErrControl)
	}
	client := s.worker.client.Load()
	if client == nil || !client.manualCompact {
		return fmt.Errorf("%w: this Claude Code process does not advertise /compact", ErrControl)
	}
	// Claude Code accepts the SDK command through its normal input stream.
	// This operation has its own journal entry and does not start a user turn.
	if err := s.worker.submit(operation{kind: "prompt", text: compactCommand, session: session}); err != nil {
		return err
	}
	s.compactBoundary = nil
	s.resultSeen = false
	s.emit(api.ChatEvent{Kind: api.ChatEventCompaction, Compaction: &api.ChatCompaction{
		Trigger: api.CompactManual, Status: api.CompactStarted,
	}})
	return nil
}

func (s *conversationState) observeCompaction(message runtimeMessage) {
	if !s.snapshot.Compacting || s.compactBoundary != nil || message.CompactMetadata.Trigger != api.CompactManual {
		return
	}
	if message.SessionID == "" || message.SessionID != s.snapshot.Runtime.Session ||
		message.UUID == "" || len(message.UUID) > 128 {
		return
	}
	tokens := message.CompactMetadata.PreTokens
	if tokens != nil && *tokens < 0 {
		tokens = nil
	}
	s.compactBoundary = &api.ChatCompaction{
		ID: message.UUID, Trigger: api.CompactManual, Status: api.CompactCompleted, PreTokens: tokens,
	}
}

func (s *conversationState) completeCompaction(message runtimeMessage) {
	result := api.ChatCompaction{Trigger: api.CompactManual, Status: api.CompactSkipped}
	switch {
	case message.IsError:
		result.Status = api.CompactFailed
		result.Detail = compactionDetail(message.Result)
	case s.compactBoundary != nil:
		result = *s.compactBoundary
	default:
		result.Detail = compactionDetail(message.Result)
	}
	s.endCompaction(result)
	if message.IsError {
		s.emit(api.ChatEvent{Kind: api.ChatEventQueue, Queue: s.snapshot.Queue, Paused: true})
		return
	}
	if err := s.nextQueued(); err != nil {
		s.emit(api.ChatEvent{Kind: api.ChatEventError, Error: &api.ChatError{Code: api.ChatErrOther, Message: err.Error()}})
	}
}

func (s *conversationState) endCompaction(result api.ChatCompaction) {
	s.compactBoundary = nil
	s.sessionState = "idle"
	s.emit(api.ChatEvent{Kind: api.ChatEventCompaction, Compaction: &result})
}

func compactionDetail(text string) string {
	return taskIntent(convstore.OneLine(text))
}

func compactionStopDetail(cause error) string {
	if cause == nil {
		return "Compaction was interrupted."
	}
	return compactionDetail(cause.Error())
}
