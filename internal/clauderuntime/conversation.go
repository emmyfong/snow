package clauderuntime

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/emmyfong/snow/internal/convstore"
	"github.com/emmyfong/snow/pkg/api"
)

// ConversationOptions binds a runtime conversation to its journal and workspace.
// Start must honor cancellation and clean up an unsuccessful initialization.
type ConversationOptions struct {
	Writer   *convstore.Writer
	Snapshot api.ChatSnapshot
	Start    func(context.Context, StartRequest) (*Client, error)
	Events   func(api.ChatEvent)
}

// StartRequest is what a new Claude process starts with: the session to
// resume, if any, and the chat's model ("claude-code/<alias>") and effort.
type StartRequest struct {
	Session, Model, Effort string
}

// Conversation owns a Claude chat's queue and controls. Claude owns model
// history and tool execution; Snow stores only its display and session binding.
type Conversation struct {
	id, agent string
	commands  chan conversationCommand
	done      chan struct{}
	final     api.ChatSnapshot // read after done closes
	finalErr  error            // read after done closes
}

type conversationCommand struct {
	input      api.ChatInput
	reply      chan error
	snap       chan api.ChatSnapshot
	close      bool
	authPause  bool
	authResume bool
}

// NewConversation starts a paused controller. It launches no runtime or model
// request until an explicit message. Restored approvals cannot authorize work in
// a new process; the runtime must ask again with a current request identity.
func NewConversation(options ConversationOptions) (*Conversation, error) {
	if options.Writer == nil || options.Start == nil || options.Snapshot.Runtime == nil {
		return nil, ErrProfile
	}
	if options.Snapshot.Running {
		return nil, fmt.Errorf("%w: the saved runtime run has no verified end; recovery is not available", ErrControl)
	}
	c := &Conversation{id: options.Writer.ID(), agent: "claude-" + rand.Text(),
		commands: make(chan conversationCommand), done: make(chan struct{})}
	snapshot := options.Snapshot
	info := *snapshot.Runtime
	info.Tasks = nil
	snapshot.Runtime = &info
	snapshot.Agent, snapshot.Conversation = c.agent, c.id
	snapshot.Running, snapshot.Pending, snapshot.Question = false, nil, nil
	if snapshot.State != api.ChatStateStopped {
		snapshot.State = api.ChatStateIdle
	}
	state := &conversationState{conversation: c, options: options, snapshot: snapshot,
		recorder: newRecorder(options.Writer), taskRuns: map[string]api.RuntimeTask{}, mayHaveRun: snapshot.Turn > 0,
		pendingQuestions: map[string]string{}}
	go state.loop()
	return c, nil
}

// ID is Snow's persisted conversation identity.
func (c *Conversation) ID() string { return c.id }

// Agent is this controller generation, which changes on explicit resume.
func (c *Conversation) Agent() string { return c.agent }

// Snapshot returns control state. The transcript stays in the server and journal
// so streaming text is not repeatedly concatenated in a second full history.
func (c *Conversation) Snapshot() api.ChatSnapshot {
	reply := make(chan api.ChatSnapshot, 1)
	select {
	case c.commands <- conversationCommand{snap: reply}:
		return <-reply
	case <-c.done:
		return c.final
	}
}

// Close stops the owned runtime, drains the journal, and releases the saved
// conversation. Stop failures leave the controller available and visible.
func (c *Conversation) Close() error {
	reply := make(chan error, 1)
	select {
	case c.commands <- conversationCommand{close: true, reply: reply}:
	case <-c.done:
		return c.finalErr
	}
	select {
	case err := <-reply:
		return err
	case <-c.done:
		select {
		case err := <-reply:
			return err
		default:
			return c.finalErr
		}
	}
}

type conversationState struct {
	conversation              *Conversation
	options                   ConversationOptions
	snapshot                  api.ChatSnapshot
	recorder                  *recorder
	worker                    *runWorker
	frames                    <-chan Frame
	ready                     <-chan *Client
	results                   <-chan operationResult
	stopQueries               <-chan chan []stopTaskRef
	stopped                   <-chan error
	closing                   []chan error
	authReplies               []chan error
	authPaused                bool
	failure                   error
	saveFailed                bool
	permissions               []pendingPermission
	taskRuns                  map[string]api.RuntimeTask
	resultSeen                bool
	sessionState              string
	streamed                  bool
	streamedThinking          bool
	mayHaveRun                bool
	sawText                   bool
	afterStop                 string
	skillSession              string
	skillNames, skillCommands []string
	// restart makes the next message start a new Claude on the same session,
	// so it takes the model or effort chosen while one was live.
	restart          bool
	stopUnconfirmed  bool
	taskState        convstore.TaskState
	pendingQuestions map[string]string
}

func (s *conversationState) loop() {
	defer func() {
		s.conversation.final = s.snapshot
		close(s.conversation.done)
	}()
	for {
		select {
		case command := <-s.conversation.commands:
			if command.authPause {
				if s.snapshot.Running || s.stopped != nil || len(s.closing) > 0 {
					command.reply <- fmt.Errorf("%w: stop chats using this connection before changing authentication", ErrControl)
					continue
				}
				s.authPaused = true
				s.authReplies = append(s.authReplies, command.reply)
				s.stop(nil)
				if s.worker == nil {
					s.finishAuthPause(nil)
				}
				continue
			}
			if command.authResume {
				s.authPaused = false
				command.reply <- nil
				continue
			}
			if command.snap != nil {
				command.snap <- s.snapshot
				continue
			}
			if command.close {
				s.closing = append(s.closing, command.reply)
				if s.stopUnconfirmed {
					s.conversation.finalErr = errors.Join(ErrStop, s.recorder.close())
					for _, reply := range s.closing {
						reply <- s.conversation.finalErr
					}
					return
				}
				s.stop(nil)
			} else {
				command.reply <- s.input(command.input)
			}
		case client := <-s.ready:
			s.skillSession, s.skillNames, s.skillCommands = "", nil, nil
			s.ready, s.frames = nil, client.Frames()
			s.mayHaveRun = true
		case result := <-s.results:
			s.operationResult(result)
		case reply := <-s.stopQueries:
			s.drainRuntimeFrames()
			var tasks []stopTaskRef
			for _, task := range s.taskRuns {
				if !terminalTask(task.State) {
					tasks = append(tasks, stopTaskRef{id: task.ID, run: task.Run})
				}
			}
			reply <- tasks
		case frame, ok := <-s.frames:
			if !ok {
				s.frames = nil
				if s.stopped == nil {
					cause := ErrClosed
					if client := s.worker.client.Load(); client != nil {
						cause = errors.Join(cause, client.Err())
					}
					s.stop(cause)
				}
			} else if err := s.frame(frame); err != nil {
				s.stop(err)
			}
		case err := <-s.recorder.failed:
			s.saveFailed = true
			s.stop(fmt.Errorf("save runtime conversation: %w", err))
		case err := <-s.stopped:
			s.drainRuntimeFrames()
			for _, task := range s.taskRuns {
				if !terminalTask(task.State) {
					err = errors.Join(err, ErrStop)
				}
			}
			s.stopped, s.frames, s.ready, s.results, s.stopQueries = nil, nil, nil, nil, nil
			if errors.Is(err, ErrStop) {
				s.stopUnconfirmed = true
				s.finishAuthPause(err)
				s.emit(api.ChatEvent{Kind: api.ChatEventError, Error: &api.ChatError{Code: api.ChatErrRuntimeStop,
					Message: "Claude did not confirm all owned work stopped. Check its tasks in the selected environment before closing."}})
				for _, reply := range s.closing {
					reply <- err
				}
				if len(s.closing) > 0 {
					s.conversation.finalErr = errors.Join(err, s.recorder.close())
					return
				}
				s.closing = nil
				continue
			}
			s.worker = nil
			s.skillSession, s.skillNames, s.skillCommands = "", nil, nil
			if err != nil && s.failure == nil {
				s.emit(api.ChatEvent{Kind: api.ChatEventError, Error: &api.ChatError{Code: api.ChatErrOther,
					Message: "Claude did not acknowledge the interrupt; process shutdown was confirmed."}})
			}
			s.finishStop(s.failure)
			s.finishAuthPause(nil)
		}
		if s.failure != nil && s.stopped == nil && s.worker != nil {
			s.stop(s.failure)
		}
		if len(s.closing) > 0 && s.worker == nil {
			err := s.recorder.close()
			s.conversation.finalErr = err
			for _, reply := range s.closing {
				reply <- err
			}
			return
		}
	}
}

func (s *conversationState) emit(event api.ChatEvent) {
	event.Pane, event.Agent = s.snapshot.Pane, s.conversation.agent
	s.snapshot.Apply(&event)
	s.snapshot.Entries = nil
	if !s.saveFailed {
		if err := s.recorder.append(event, s.snapshot.Runtime.Session); err != nil {
			s.saveFailed, s.failure = true, err
		}
		if s.updateTaskState(event) {
			s.taskState.At = time.Now()
			savedState := s.taskState
			savedState.Pending = slices.Clone(s.taskState.Pending)
			if err := s.recorder.saveRecord(&savedState); err != nil {
				s.saveFailed, s.failure = true, err
			}
		}
	}
	if s.options.Events != nil {
		s.options.Events(event)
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
