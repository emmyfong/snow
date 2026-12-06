package eval

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/emmyfong/snow/internal/agent"
	"github.com/emmyfong/snow/internal/convstore"
	"github.com/emmyfong/snow/internal/provider"
	"github.com/emmyfong/snow/internal/provider/providertest"
)

// validSettings returns settings a trial can reproduce.
func validSettings() Settings {
	return Settings{
		CodeVersion: "abc1234",
		Runtime:     "direct",
		Model:       "fake/model-1",
		Effort:      "medium",
		TaskSet:     "v1",
		Tools:       "builtin",
	}
}

// TestTrialManifest records reproducible settings and rejects a live trial
// without its required budget or connection.
func TestTrialManifest(t *testing.T) {
	tests := []struct {
		name     string
		settings Settings
		manifest TrialManifest
		want     string
	}{
		{
			name:     "valid",
			settings: validSettings(),
			manifest: TrialManifest{TaskID: "small-edit"},
		},
		{
			name:     "missing code version",
			settings: func() Settings { s := validSettings(); s.CodeVersion = ""; return s }(),
			manifest: TrialManifest{TaskID: "small-edit"},
			want:     "code version is empty",
		},
		{
			name:     "missing runtime",
			settings: func() Settings { s := validSettings(); s.Runtime = ""; return s }(),
			manifest: TrialManifest{TaskID: "small-edit"},
			want:     "runtime is empty",
		},
		{
			name:     "missing model",
			settings: func() Settings { s := validSettings(); s.Model = ""; return s }(),
			manifest: TrialManifest{TaskID: "small-edit"},
			want:     "model is empty",
		},
		{
			name:     "missing task set",
			settings: func() Settings { s := validSettings(); s.TaskSet = ""; return s }(),
			manifest: TrialManifest{TaskID: "small-edit"},
			want:     "task set is empty",
		},
		{
			name:     "missing task ID",
			settings: validSettings(),
			manifest: TrialManifest{},
			want:     "task ID is empty",
		},
		{
			name:     "live without connection",
			settings: func() Settings { s := validSettings(); s.Live = true; return s }(),
			manifest: TrialManifest{TaskID: "small-edit", Budget: Budget{MaxTrials: 1}},
			want:     "needs a connection",
		},
		{
			name:     "live without budget",
			settings: func() Settings { s := validSettings(); s.Live = true; s.Connection = "cc"; return s }(),
			manifest: TrialManifest{TaskID: "small-edit"},
			want:     "needs a budget",
		},
		{
			name:     "live with connection and budget",
			settings: func() Settings { s := validSettings(); s.Live = true; s.Connection = "cc"; return s }(),
			manifest: TrialManifest{TaskID: "small-edit", Budget: Budget{MaxTrials: 1}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.manifest.Settings = tt.settings
			err := tt.manifest.Validate()
			if tt.want == "" {
				if err != nil {
					t.Fatalf("validate: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("validate passed; want %q", tt.want)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error %q does not contain %q", err, tt.want)
			}
		})
	}
}

// TestTrialRunnerRefusesOverBudget proves the runner never starts a trial
// when the budget is exhausted.
func TestTrialRunnerRefusesOverBudget(t *testing.T) {
	budget := &Budget{MaxTrials: 1}
	if err := budget.TryLaunch(); err != nil {
		t.Fatal(err)
	}
	r := Runner{
		Provider: providertest.New("fake"),
		Model:    "fake/model-1",
		Settings: validSettings(),
		Budget:   budget,
	}
	_, err := r.Run(t.Context(), smallEditTask())
	if !errors.Is(err, ErrBudget) {
		t.Fatalf("error %v; want ErrBudget", err)
	}
}

// TestTrialRunnerLiveNeedsBudget proves a live run cannot start without an
// enabled budget.
func TestTrialRunnerLiveNeedsBudget(t *testing.T) {
	settings := validSettings()
	settings.Live = true
	settings.Connection = "cc"
	r := Runner{
		Provider: providertest.New("fake"),
		Model:    "fake/model-1",
		Settings: settings,
	}
	_, err := r.Run(t.Context(), smallEditTask())
	if err == nil || !strings.Contains(err.Error(), "budget") {
		t.Fatalf("error %v; want a budget error", err)
	}
}

// TestTrialRunnerRejectsUnappliedSettings rejects a setting the runner
// cannot honor.
func TestTrialRunnerRejectsUnappliedSettings(t *testing.T) {
	tests := []struct {
		name string
		edit func(*Settings)
		want string
	}{
		{
			name: "model",
			edit: func(s *Settings) { s.Model = "other/model" },
			want: "does not match the runner model",
		},
		{
			name: "runtime",
			edit: func(s *Settings) { s.Runtime = "claude-code" },
			want: "only the direct runtime",
		},
		{
			name: "tools",
			edit: func(s *Settings) { s.Tools = "custom" },
			want: "only the builtin tool set",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			settings := validSettings()
			tt.edit(&settings)
			r := Runner{
				Provider: providertest.New("fake"),
				Model:    "fake/model-1",
				Settings: settings,
			}
			_, err := r.Run(t.Context(), smallEditTask())
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error %v; want %q", err, tt.want)
			}
		})
	}
}

// TestTrialRunnerAppliesSettings proves the recorded model and effort reach
// the provider, and the system prompt is used.
func TestTrialRunnerAppliesSettings(t *testing.T) {
	fake := providertest.New("fake", successReplies(smallEditTask())...)
	r := Runner{
		Provider: fake,
		Model:    "fake/model-1",
		System:   "test system",
		Settings: validSettings(),
		Timeout:  10 * time.Second,
	}
	res, err := r.Run(t.Context(), smallEditTask())
	if err != nil {
		t.Fatal(err)
	}
	if res.Settings.Model != "fake/model-1" || res.Settings.Effort != "medium" ||
		res.Settings.Runtime != "direct" || res.Settings.Tools != "builtin" {
		t.Fatalf("settings %+v; want the applied values", res.Settings)
	}
	requests := fake.Requests()
	if len(requests) == 0 {
		t.Fatal("the provider received no request")
	}
	if requests[0].Effort != provider.EffortMedium {
		t.Fatalf("effort %q; want medium", requests[0].Effort)
	}
	if requests[0].System != "test system" {
		t.Fatalf("system %q; want the runner system", requests[0].System)
	}
}

// TestWaitModeRejectsFailedChange stops when auto mode did not take effect.
func TestWaitModeRejectsFailedChange(t *testing.T) {
	tests := []struct {
		name string
		mode *agent.ModeChanged
		want string
	}{
		{
			name: "save failed",
			mode: &agent.ModeChanged{Mode: agent.ModeAsk, Failure: &agent.Failure{Kind: agent.FailSave, Message: "disk full"}},
			want: "mode change failed",
		},
		{
			name: "mode did not change",
			mode: &agent.ModeChanged{Mode: agent.ModeAsk},
			want: "want auto",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			events := make(chan agent.Event, 1)
			events <- agent.Event{Body: tt.mode}
			err := waitMode(context.Background(), events, time.Second)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error %v; want %q", err, tt.want)
			}
		})
	}
}

// TestTrialRunnerDeniesOutsideApproval proves an outside path does not hang
// the turn and is refused.
func TestTrialRunnerDeniesOutsideApproval(t *testing.T) {
	fake := providertest.New("fake",
		toolReply("read-1", "read", `{"path":"../outside.txt"}`),
		textReply("done"),
	)
	r := Runner{
		Provider: fake,
		Model:    "fake/model-1",
		Settings: validSettings(),
		Timeout:  time.Second,
	}
	res, err := r.Run(t.Context(), smallEditTask())
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Check.Passed {
		t.Fatal("the check passed; the edit never ran")
	}
	found := false
	for _, rec := range res.Records {
		tr, ok := rec.(*convstore.ToolResult)
		if ok && tr.IsError && strings.Contains(tr.Content, "outside the workspace") {
			found = true
		}
	}
	if !found {
		t.Fatalf("no refused result for the outside path: %+v", res.Records)
	}
}
