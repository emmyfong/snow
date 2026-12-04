package clauderuntime

import (
	"slices"
	"time"
	"unicode/utf8"

	"github.com/emmyfong/snow/internal/convstore"
	"github.com/emmyfong/snow/pkg/api"
)

// observeTask folds a controller event into the task state and saves the
// state when the event changed it.
func (s *conversationState) observeTask(event api.ChatEvent) {
	if !s.updateTaskState(event) {
		return
	}
	s.taskState.At = time.Now()
	saved := s.taskState
	saved.Pending = slices.Clone(s.taskState.Pending)
	if err := s.recorder.saveRecord(&saved); err != nil {
		s.saveFailed, s.failure = true, err
	}
}

func (s *conversationState) updateTaskState(event api.ChatEvent) bool {
	switch event.Kind {
	case api.ChatEventTurnStarted:
		if s.taskState.Turns == 0 && event.Text != "" {
			s.taskState.Intent = taskIntent(event.Text)
		}
		s.taskState.Turns, s.taskState.Outcome = event.Turn, ""
		return true
	case api.ChatEventQuestion:
		if event.Question == nil {
			// The open question was cleared by a stop or a cancelled permission.
			// The controller asks one question at a time, so no other stays open.
			clear(s.pendingQuestions)
			return s.snapshotPendingQuestions()
		}
		s.pendingQuestions[event.Question.ID] = event.Question.Text
		return s.snapshotPendingQuestions()
	case api.ChatEventAnswered:
		if event.Question == nil {
			return false
		}
		delete(s.pendingQuestions, event.Question.ID)
		return s.snapshotPendingQuestions()
	case api.ChatEventTurnEnded:
		clear(s.pendingQuestions)
		s.taskState.Outcome = string(event.Reason)
		s.snapshotPendingQuestions()
		return true
	}
	return false
}

func (s *conversationState) snapshotPendingQuestions() bool {
	s.taskState.Pending = s.taskState.Pending[:0]
	for _, text := range s.pendingQuestions {
		s.taskState.Pending = append(s.taskState.Pending, text)
	}
	slices.Sort(s.taskState.Pending)
	return true
}

// taskIntent returns the first request cut to at most MaxTaskIntent bytes.
// The cut stays on a rune boundary, so a multibyte character is never split.
func taskIntent(text string) string {
	if len(text) <= convstore.MaxTaskIntent {
		return text
	}
	cut := convstore.MaxTaskIntent
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut]
}
