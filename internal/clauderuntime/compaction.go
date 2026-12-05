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

func savedCompactions(entries []api.ChatEntry) map[string]struct{} {
	seen := make(map[string]struct{})
	for _, entry := range entries {
		if entry.Compaction != nil && entry.Compaction.ID != "" {
			seen[entry.Compaction.ID] = struct{}{}
		}
	}
	return seen
}

func (s *conversationState) observeCompaction(message runtimeMessage) {
	trigger := message.CompactMetadata.Trigger
	if message.SessionID == "" || message.SessionID != s.snapshot.Runtime.Session ||
		message.UUID == "" || len(message.UUID) > 128 ||
		(trigger != api.CompactAuto && trigger != api.CompactManual) {
		return
	}
	if _, seen := s.seenCompactions[message.UUID]; seen {
		return
	}
	tokens := message.CompactMetadata.PreTokens
	if tokens != nil && *tokens < 0 {
		tokens = nil
	}
	boundary := api.ChatCompaction{
		ID: message.UUID, Trigger: trigger, Status: api.CompactCompleted, PreTokens: tokens,
	}
	if s.snapshot.Compacting && trigger == api.CompactManual {
		if s.compactBoundary == nil {
			s.compactBoundary = &boundary
		}
		return
	}
	s.showCompaction(boundary)
}

func (s *conversationState) showCompaction(result api.ChatCompaction) {
	if result.ID != "" {
		s.seenCompactions[result.ID] = struct{}{}
	}
	s.emit(api.ChatEvent{Kind: api.ChatEventCompaction, Compaction: &result})
}

func (s *conversationState) completeCompaction(message runtimeMessage) {
	status := api.CompactSkipped
	detail := compactionDetail(message.Result)
	if message.IsError {
		status = api.CompactFailed
		if s.compactBoundary != nil {
			detail = strings.TrimSpace("Claude Code returned an error after compaction. " + detail)
		}
	}
	s.endCompaction(status, detail)
	if message.IsError {
		s.emit(api.ChatEvent{Kind: api.ChatEventQueue, Queue: s.snapshot.Queue, Paused: true})
		return
	}
	if err := s.nextQueued(); err != nil {
		s.emit(api.ChatEvent{Kind: api.ChatEventError, Error: &api.ChatError{Code: api.ChatErrOther, Message: err.Error()}})
	}
}

func (s *conversationState) endCompaction(status, detail string) {
	result := api.ChatCompaction{Trigger: api.CompactManual, Status: status, Detail: detail}
	if s.compactBoundary != nil {
		// The boundary confirms compaction. The final result can still report
		// an error about the command that produced it.
		result = *s.compactBoundary
		if status == api.CompactFailed {
			result.Detail = detail
		}
	}
	s.compactBoundary = nil
	s.sessionState = "idle"
	s.showCompaction(result)
}

func compactionDetail(text string) string {
	return taskIntent(convstore.OneLine(text))
}

func (s *conversationState) stopCompaction(cause error) {
	detail := "Compaction was interrupted."
	if s.compactBoundary != nil {
		detail = "Claude Code stopped before returning a final result."
	}
	if cause != nil {
		detail = strings.TrimSpace(detail + " " + compactionDetail(cause.Error()))
	}
	s.endCompaction(api.CompactFailed, detail)
}
