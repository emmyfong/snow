package clauderuntime

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/emmyfong/snow/internal/convstore"
	"github.com/emmyfong/snow/pkg/api"
)

// recorder keeps disk writes off the conversation controller. Its bounded queue
// and error channel let the controller stop a run if progress cannot be saved.
type recorder struct {
	w       *convstore.Writer
	queue   chan convstore.RuntimeEvent
	records chan convstore.Record
	failed  chan error
	done    chan struct{}
	err     error // read after done closes
	// text holds streamed text or thinking not yet queued. Both arrive in
	// hundreds of small pieces a second, more than the queue holds; merged,
	// they rebuild the same entry. Only the controller goroutine touches it.
	text        *api.ChatEvent
	textSession string
}

// maxMergedText bounds one merged text record, so a long reply still
// reaches the disk in parts while it streams.
const maxMergedText = 16 << 10

func newRecorder(w *convstore.Writer) *recorder {
	r := &recorder{w: w, queue: make(chan convstore.RuntimeEvent, 256), records: make(chan convstore.Record, 256),
		failed: make(chan error, 1), done: make(chan struct{})}
	go r.run()
	return r
}

func (r *recorder) append(event api.ChatEvent, session string) error {
	if (event.Kind == api.ChatEventText || event.Kind == api.ChatEventThinking) && event.Error == nil {
		if r.text != nil && r.text.Kind == event.Kind && r.textSession == session && len(r.text.Text)+len(event.Text) <= maxMergedText {
			r.text.Text += event.Text
			return nil
		}
		if err := r.flushText(); err != nil {
			return err
		}
		r.text, r.textSession = &event, session
		return nil
	}
	if err := r.flushText(); err != nil {
		return err
	}
	return r.queueEvent(event, session)
}

// saveRecord queues a durable state record for the writer goroutine. Records
// and events use separate queues, so the file does not order a record against
// an event. Each kind keeps its own order, and the last record of a kind wins.
func (r *recorder) saveRecord(record convstore.Record) error {
	select {
	case <-r.done:
		return errors.Join(ErrClosed, r.err)
	case r.records <- record:
		return nil
	default:
		return ErrBackpressure
	}
}

// flushText queues the merged streamed text, if any.
func (r *recorder) flushText() error {
	if r.text == nil {
		return nil
	}
	event, session := *r.text, r.textSession
	r.text = nil
	return r.queueEvent(event, session)
}

func (r *recorder) queueEvent(event api.ChatEvent, session string) error {
	record, err := r.record(event, session)
	if err != nil {
		return err
	}
	select {
	case <-r.done:
		return errors.Join(ErrClosed, r.err)
	case r.queue <- record:
		return nil
	default:
		return ErrBackpressure
	}
}

// record turns event into the record saved for it.
func (r *recorder) record(event api.ChatEvent, session string) (convstore.RuntimeEvent, error) {
	display, err := json.Marshal(event)
	if err != nil {
		return convstore.RuntimeEvent{}, fmt.Errorf("encode runtime event: %w", err)
	}
	record := convstore.RuntimeEvent{At: time.Now(), Session: session, Display: display}
	if event.Kind == api.ChatEventTurnStarted {
		record.User = event.Text
	}
	if event.Kind == api.ChatEventTitle && event.Error == nil {
		record.Title = event.Text
	}
	if event.Kind == api.ChatEventModel && event.Error == nil {
		record.Model = event.Model
	}
	return record, nil
}

func (r *recorder) run() {
	defer close(r.done)
	events, records := r.queue, r.records
	for events != nil || records != nil {
		var err error
		select {
		case event, ok := <-events:
			if !ok {
				events = nil
				continue
			}
			batch := []convstore.RuntimeEvent{event}
		drainEvents:
			for len(batch) < 32 {
				select {
				case next, ok := <-events:
					if !ok {
						events = nil
						break drainEvents
					}
					batch = append(batch, next)
				default:
					break drainEvents
				}
			}
			err = r.w.AppendRuntime(batch)
		case record, ok := <-records:
			if !ok {
				records = nil
				continue
			}
			err = r.w.Append(record)
		}
		if err != nil {
			r.err = err
			r.failed <- err
			return
		}
	}
}

func (r *recorder) close() error {
	var flushErr error
	if r.text != nil {
		// The writer still drains the queue, so waiting for room is safe,
		// and the last piece of a reply is not lost to a full queue.
		var record convstore.RuntimeEvent
		if record, flushErr = r.record(*r.text, r.textSession); flushErr == nil {
			select {
			case r.queue <- record:
			case <-r.done:
				flushErr = errors.Join(ErrClosed, r.err)
			}
		}
		r.text = nil
	}
	close(r.queue)
	close(r.records)
	<-r.done
	return errors.Join(flushErr, r.err, r.w.Close())
}
