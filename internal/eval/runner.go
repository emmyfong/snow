package eval

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/emmyfong/snow/internal/agent"
	"github.com/emmyfong/snow/internal/convstore"
	"github.com/emmyfong/snow/internal/provider"
	"github.com/emmyfong/snow/internal/shell"
	"github.com/emmyfong/snow/internal/tool"
	"github.com/emmyfong/snow/internal/usage"
	"github.com/emmyfong/snow/pkg/api"
)

// Runner runs one task through the production direct-API agent loop.
type Runner struct {
	Provider provider.Provider
	Model    string // "provider/model"
	System   string
	Now      func() time.Time
	// Settings are recorded with the result. Runtime defaults to "direct",
	// Model defaults to the runner's model, and Tools defaults to "builtin".
	Settings Settings
	// Budget bounds a live trial. A nil budget is unbounded for a fixture
	// run, and refused when Settings.Live is true.
	Budget *Budget
	// Answer answers a question the agent asks. Nil picks the first option,
	// or sends "continue" when there is none.
	Answer  func(*agent.Question) agent.QuestionReply
	Timeout time.Duration // per turn; nil means two minutes
}

// Result is one trial's outcome: the independent check, the observable
// usage, the context occupancy, and the effort the run took.
type Result struct {
	TaskID      string
	Settings    Settings
	Check       CheckResult
	Usage       api.UsageState
	Context     api.ContextState
	Latency     time.Duration
	Turns       int
	Questions   int
	Corrections int
	Records     []convstore.Record
}

// Run starts a fresh conversation, sends the task's prompts in order,
// answers questions, and checks the outcome. It never trusts the model's
// claim of success.
func (r Runner) Run(ctx context.Context, task Task) (Result, error) {
	if r.Provider == nil {
		return Result{}, errors.New("eval: no provider")
	}
	if r.Model == "" {
		return Result{}, errors.New("eval: no model")
	}
	settings := r.Settings
	if settings.Runtime == "" {
		settings.Runtime = "direct"
	}
	if settings.Model == "" {
		settings.Model = r.Model
	}
	if settings.Tools == "" {
		settings.Tools = "builtin"
	}
	if err := settings.Validate(); err != nil {
		return Result{}, err
	}
	if settings.Runtime != "direct" {
		return Result{}, fmt.Errorf("eval: the runner supports only the direct runtime, got %q", settings.Runtime)
	}
	if settings.Model != r.Model {
		return Result{}, fmt.Errorf("eval: the settings model %q does not match the runner model %q", settings.Model, r.Model)
	}
	if settings.Tools != "builtin" {
		return Result{}, fmt.Errorf("eval: the runner supports only the builtin tool set, got %q", settings.Tools)
	}
	if settings.Live && (r.Budget == nil || !r.Budget.Enabled()) {
		return Result{}, errors.New("eval: a live trial needs an enabled budget")
	}
	if err := r.Budget.TryLaunch(); err != nil {
		return Result{}, err
	}
	launched := true
	defer func() {
		if launched {
			// A run that never produced usage must still free its slot, and
			// its spend is unknown, so the remaining budget stays a lower
			// bound.
			r.Budget.Finish(api.UsageTotals{}, true)
		}
	}()
	timeout := r.Timeout
	if timeout == 0 {
		timeout = 2 * time.Minute
	}

	dir, err := os.MkdirTemp("", "snow-eval-workspace-*")
	if err != nil {
		return Result{}, fmt.Errorf("eval: workspace: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	storeDir, err := os.MkdirTemp("", "snow-eval-store-*")
	if err != nil {
		return Result{}, fmt.Errorf("eval: store: %w", err)
	}
	defer func() { _ = os.RemoveAll(storeDir) }()

	if err := task.Setup(dir); err != nil {
		return Result{}, err
	}
	store, err := convstore.Open(storeDir)
	if err != nil {
		return Result{}, fmt.Errorf("eval: open store: %w", err)
	}
	providers := provider.NewRegistry()
	if err := providers.Register(r.Provider); err != nil {
		return Result{}, fmt.Errorf("eval: register provider: %w", err)
	}

	events := make(chan agent.Event, 4096)
	conv, err := agent.Start(agent.Config{
		Store:     store,
		Providers: providers,
		Tools:     tool.Builtin(),
		Folder:    tool.Folder{Path: dir},
		Shell:     shell.Profile{},
		System:    r.System,
		Events:    func(e agent.Event) { events <- e },
		Now:       r.Now,
	}, convstore.Meta{Model: r.Model, Effort: settings.Effort})
	if err != nil {
		return Result{}, fmt.Errorf("eval: start: %w", err)
	}
	defer func() { _ = conv.Close() }()

	if err := conv.SetMode(agent.ModeAuto); err != nil {
		return Result{}, fmt.Errorf("eval: set mode: %w", err)
	}
	if err := waitMode(ctx, events, timeout); err != nil {
		return Result{}, fmt.Errorf("eval: auto mode: %w", err)
	}

	start := time.Now()
	result := Result{TaskID: task.ID, Settings: settings}
	for i, prompt := range task.Prompts {
		if i > 0 {
			result.Corrections++
		}
		if err := conv.Send(prompt); err != nil {
			return Result{}, fmt.Errorf("eval: send prompt %d: %w", i+1, err)
		}
		if err := r.waitTurn(ctx, conv, events, &result, timeout); err != nil {
			return Result{}, fmt.Errorf("eval: prompt %d: %w", i+1, err)
		}
		if err := waitIdle(ctx, conv, timeout); err != nil {
			return Result{}, fmt.Errorf("eval: idle after prompt %d: %w", i+1, err)
		}
	}
	result.Latency = time.Since(start)

	if err := conv.Close(); err != nil {
		return Result{}, fmt.Errorf("eval: close: %w", err)
	}
	loaded, err := store.Load(conv.ID())
	if err != nil {
		return Result{}, fmt.Errorf("eval: load: %w", err)
	}
	result.Records = loaded.Records
	result.Usage = usage.Account(loaded)
	result.Context = usage.Context(loaded)
	result.Check = task.Check(CheckEnv{Folder: dir, Records: loaded.Records})
	r.Budget.Finish(result.Usage.Totals, result.Usage.Unknown > 0 || result.Usage.Totals.LowerBound)
	launched = false
	return result, nil
}

// waitTurn reads events until the turn ends, answering any question.
func (r Runner) waitTurn(ctx context.Context, conv *agent.Conversation, events <-chan agent.Event, result *Result, timeout time.Duration) error {
	t := time.NewTimer(timeout)
	defer t.Stop()
	for {
		select {
		case e := <-events:
			switch b := e.Body.(type) {
			case *agent.TurnStarted:
				result.Turns++
			case *agent.Question:
				result.Questions++
				if err := conv.Reply(r.answer(b)); err != nil {
					return fmt.Errorf("answer question: %w", err)
				}
			case *agent.ApprovalRequest:
				if err := conv.Answer(r.approval(b)); err != nil {
					return fmt.Errorf("answer approval: %w", err)
				}
			case *agent.TurnEnded:
				switch b.Reason {
				case agent.EndDone:
					return nil
				case agent.EndInterrupted:
					return errors.New("the turn was interrupted")
				default:
					return fmt.Errorf("the turn failed: %+v", b.Failure)
				}
			}
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
			return errors.New("the turn timed out")
		}
	}
}

// answer answers a question with the runner's policy.
func (r Runner) answer(q *agent.Question) agent.QuestionReply {
	if r.Answer != nil {
		return r.Answer(q)
	}
	if len(q.Options) > 0 {
		return agent.QuestionReply{ID: q.ID, Picked: []string{q.Options[0].Label}}
	}
	return agent.QuestionReply{ID: q.ID, Other: "continue"}
}

// approval answers an approval request. The task workspace is the only safe
// place, so a call that names an outside path is refused.
func (r Runner) approval(req *agent.ApprovalRequest) agent.Answer {
	if len(req.Outside) > 0 {
		return agent.Answer{ID: req.ID, Decision: agent.DecisionNo, Reason: "eval: outside the workspace"}
	}
	return agent.Answer{ID: req.ID, Decision: agent.DecisionYes}
}

// waitMode waits until the conversation runs in auto mode. A failed save
// leaves the old mode in force, so the run stops instead of hanging on
// approval requests.
func waitMode(ctx context.Context, events <-chan agent.Event, timeout time.Duration) error {
	t := time.NewTimer(timeout)
	defer t.Stop()
	for {
		select {
		case e := <-events:
			m, ok := e.Body.(*agent.ModeChanged)
			if !ok {
				continue
			}
			if m.Failure != nil {
				return fmt.Errorf("the mode change failed: %+v", m.Failure)
			}
			if m.Mode != agent.ModeAuto {
				return fmt.Errorf("the mode is %q, want auto", m.Mode)
			}
			return nil
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
			return errors.New("timed out")
		}
	}
}

// waitIdle waits until the conversation's loop has ended the turn.
func waitIdle(ctx context.Context, conv *agent.Conversation, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	for !conv.Idle() {
		if time.Now().After(deadline) {
			return errors.New("the conversation never became idle")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		}
	}
	return nil
}
