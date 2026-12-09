package server

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"
	"reflect"
	"slices"
	"time"

	"github.com/emmyfong/snow/internal/files"
	"github.com/emmyfong/snow/internal/viewer"
	"github.com/emmyfong/snow/pkg/api"
)

// ErrViewerBusy is returned for a viewer action while an earlier one still
// waits for the disk.
var ErrViewerBusy = errors.New("the viewer is still busy with an earlier action")

// viewerJobs bounds the actions a viewer pane holds while it reads.
const viewerJobs = 8

// viewerPoll is how often the viewer reads the file again, so an agent's
// change shows without a key.
var viewerPoll = 2 * time.Second

// viewerStateBudget is the most a viewer's state may take as JSON, so it
// fits in one frame with room for the envelope.
const viewerStateBudget = api.MaxFrameSize * 3 / 4

// viewerKind is the read-only viewer: a bounded, highlighted file with the
// lines a recorded change still explains marked.
func viewerKind() sideKind {
	return sideKind{Name: api.PaneViewer, Title: "Viewer", Open: openViewer}
}

// viewerPane is the model goroutine's half of a viewer pane. Its worker
// reads the file and hands each new state over through Apply.
type viewerPane struct {
	dirty    map[string]map[*client]bool
	state    api.ViewerState
	tabs     []api.ViewerTab
	active   int
	current  viewerJob
	evidence func(string) []viewer.Evidence
	jobs     chan viewerJob
	cancel   context.CancelFunc
	done     chan struct{}
}

// viewerJob is one file to read and the evidence that explains its marks.
type viewerJob struct {
	path     string
	line     int
	evidence []viewer.Evidence
	revision uint64
	budget   int
}

func openViewer(ctx sideContext) (sidePane, error) {
	runCtx, cancel := context.WithCancel(context.Background())
	p := &viewerPane{
		state:    api.ViewerState{Folder: ctx.Folder, Loading: true},
		current:  viewerJob{budget: viewerStateBudget},
		evidence: ctx.ViewerEvidence,
		jobs:     make(chan viewerJob, viewerJobs),
		cancel:   cancel,
		done:     make(chan struct{}),
	}
	w := &viewerWorker{
		folder:   ctx.Folder,
		osFolder: files.OSPath(ctx.Folder, ctx.Distro),
		apply: func(st api.ViewerState, revision uint64) {
			ctx.Apply(func() {
				if revision == p.current.revision {
					p.state = st
				}
			})
		},
	}
	go func() {
		defer close(p.done)
		w.run(runCtx, p.jobs)
	}()
	return p, nil
}

// State implements sidePane.
func (p *viewerPane) State() api.SideState {
	st := p.state
	st.Tabs, st.Active = slices.Clone(p.tabs), p.active
	return &st
}

func (p *viewerPane) start(j viewerJob) error {
	j.revision = p.current.revision + 1
	select {
	case p.jobs <- j:
	default:
		return ErrViewerBusy
	}
	p.current = j
	p.state.Loading = true
	return nil
}

// Close implements sidePane.
func (p *viewerPane) Close() error {
	p.cancel()
	<-p.done
	return nil
}

// viewerWorker reads a viewer pane's file on its own goroutine.
type viewerWorker struct {
	folder   string
	osFolder string
	cur      api.ViewerState
	apply    func(api.ViewerState, uint64)
}

// run reads the empty viewer, then each job, and reads the file again on
// each tick, until ctx ends.
func (w *viewerWorker) run(ctx context.Context, jobs <-chan viewerJob) {
	job := viewerJob{budget: viewerStateBudget}
	w.publish(job, true)
	tick := time.NewTicker(viewerPoll)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case job = <-jobs:
			for len(jobs) > 0 {
				job = <-jobs
			}
			w.publish(job, true)
		case <-tick.C:
			w.publish(job, false)
		}
	}
}

// read builds a state from the file. A failure is the state's Error, so
// the last good text stays visible only until the file is read again.
func (w *viewerWorker) read(job viewerJob) api.ViewerState {
	next := api.ViewerState{Folder: w.folder, Path: job.path, Reveal: job.line}
	if job.path == "" {
		return next
	}
	osPath := filepath.Join(w.osFolder, filepath.FromSlash(job.path))
	d, err := viewer.Read(osPath)
	if err != nil {
		var pathErr *fs.PathError
		if errors.As(err, &pathErr) {
			next.Error = job.path + ": " + pathErr.Err.Error()
		} else {
			next.Error = err.Error()
		}
		return next
	}
	next.Binary, next.Truncated, next.Limit = d.Binary, d.Truncated, d.Limit
	if !d.Binary {
		lines, attribution, stale := viewer.Apply(d.Lines, job.evidence)
		next.Attribution, next.Stale = attribution, stale
		next.Lines = make([]api.ViewerLine, 0, len(lines))
		for _, l := range lines {
			next.Lines = append(next.Lines, api.ViewerLine{Number: l.Number, Text: l.Text, Mark: l.Mark})
		}
	}
	return next
}

// publish hands next over when it differs from the last state, or always
// when force is set.
func (w *viewerWorker) publish(job viewerJob, force bool) {
	next := w.read(job)
	fitViewerState(&next, job.budget)
	if !force && reflect.DeepEqual(next, w.cur) {
		return
	}
	w.cur = next
	w.apply(next, job.revision)
}

// fitViewerState cuts st until its JSON fits viewerStateBudget, from the
// end, so the start of the file survives.
func fitViewerState(st *api.ViewerState, budget int) {
	for sizeViewer(st) > budget && len(st.Lines) > 1 {
		keep := len(st.Lines) * 3 / 4
		if keep < 1 {
			keep = 1
		}
		st.Lines = st.Lines[:keep]
		st.Truncated = true
		if st.Limit == "" {
			st.Limit = "The viewer cuts this file to fit its pane."
		}
	}
}

func sizeViewer(st *api.ViewerState) int {
	b, err := json.Marshal(st)
	if err != nil {
		return 0
	}
	return len(b)
}
