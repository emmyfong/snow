package eval

import (
	"errors"
	"fmt"
	"strings"
)

// Settings are the inputs a comparison holds constant. CodeVersion names
// the build under test; the other fields name the runtime, model, effort,
// task set, and tool set.
type Settings struct {
	CodeVersion string
	Runtime     string // "direct" or an external runtime kind
	Model       string // "provider/model"
	Effort      string
	TaskSet     string
	Tools       string
	Live        bool
	Connection  string // required for a live trial
}

// Validate rejects settings that cannot reproduce a trial.
func (s Settings) Validate() error {
	var missing []string
	if s.CodeVersion == "" {
		missing = append(missing, "code version")
	}
	if s.Runtime == "" {
		missing = append(missing, "runtime")
	}
	if s.Model == "" {
		missing = append(missing, "model")
	}
	if s.TaskSet == "" {
		missing = append(missing, "task set")
	}
	if len(missing) > 0 {
		return fmt.Errorf("trial settings: %s is empty", strings.Join(missing, ", "))
	}
	if s.Live && s.Connection == "" {
		return errors.New("trial settings: a live trial needs a connection")
	}
	return nil
}

// TrialManifest records one planned or completed trial: its settings, its
// task inputs, and its budget.
type TrialManifest struct {
	Settings Settings
	TaskID   string
	Inputs   []string
	Budget   Budget
}

// Validate rejects a manifest that cannot reproduce or bound the trial.
func (m TrialManifest) Validate() error {
	if err := m.Settings.Validate(); err != nil {
		return err
	}
	if m.TaskID == "" {
		return errors.New("trial manifest: task ID is empty")
	}
	if m.Settings.Live && !m.Budget.Enabled() {
		return errors.New("trial manifest: a live trial needs a budget")
	}
	return nil
}
