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
			intent := event.Text
			if len(intent) > convstore.MaxTaskIntent {
				intent = intent[:convstore.MaxTaskIntent]
				for !utf8.ValidString(intent) {
					intent = intent[:len(intent)-1]
				}
			}
			s.taskState.Intent = intent
		}
		s.taskState.Turns, s.taskState.Outcome = event.Turn, ""
		return true
	case api.ChatEventQuestion:
		if event.Question == nil {
			return false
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
		s.taskState.Outcome = string(event.Reason)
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
