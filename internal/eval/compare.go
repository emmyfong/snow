package eval

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/emmyfong/snow/pkg/api"
)

// Change names one setting an experiment intends to change.
type Change string

const (
	// ChangeCode is the build under test.
	ChangeCode Change = "code"
	// ChangeModel is the model.
	ChangeModel Change = "model"
	// ChangeEffort is the model's effort setting.
	ChangeEffort Change = "effort"
	// ChangeRuntime is the runtime kind.
	ChangeRuntime Change = "runtime"
	// ChangeTools is the tool set.
	ChangeTools Change = "tools"
)

// Comparison is a baseline and one candidate. Changed names the one setting
// the experiment intends to differ; every other setting must match.
type Comparison struct {
	Baseline  Result
	Candidate Result
	Changed   []Change
}

// Validate rejects a comparison whose settings differ outside the declared
// change, or whose declared change did not happen.
func (c Comparison) Validate() error {
	if c.Baseline.TaskID != c.Candidate.TaskID {
		return fmt.Errorf("comparison: baseline task %q, candidate task %q", c.Baseline.TaskID, c.Candidate.TaskID)
	}
	if err := c.Baseline.Settings.Validate(); err != nil {
		return fmt.Errorf("comparison: baseline settings: %w", err)
	}
	if err := c.Candidate.Settings.Validate(); err != nil {
		return fmt.Errorf("comparison: candidate settings: %w", err)
	}
	b, d := c.Baseline.Settings, c.Candidate.Settings
	fields := []struct {
		name   string
		change Change
		differ bool
	}{
		{"code version", ChangeCode, b.CodeVersion != d.CodeVersion},
		{"model", ChangeModel, b.Model != d.Model},
		{"effort", ChangeEffort, b.Effort != d.Effort},
		{"runtime", ChangeRuntime, b.Runtime != d.Runtime},
		{"tool set", ChangeTools, b.Tools != d.Tools},
	}
	var problems []string
	for _, f := range fields {
		declared := slices.Contains(c.Changed, f.change)
		switch {
		case f.differ && !declared:
			problems = append(problems, f.name+" differs")
		case !f.differ && declared:
			problems = append(problems, f.name+" did not change")
		}
	}
	if b.TaskSet != d.TaskSet {
		problems = append(problems, "task set differs")
	}
	if b.Live != d.Live {
		problems = append(problems, "live mode differs")
	}
	if b.Connection != d.Connection {
		problems = append(problems, "connection differs")
	}
	if len(problems) > 0 {
		return fmt.Errorf("comparison: settings are not comparable: %s", strings.Join(problems, ", "))
	}
	return nil
}

// Report renders the comparison: quality, effort, usage, context occupancy,
// and a recommendation. A comparison whose settings do not match renders a
// short not-comparable report and no adoption.
func (c Comparison) Report() string {
	if err := c.Validate(); err != nil {
		var b strings.Builder
		fmt.Fprintf(&b, "Task: %s\n\nNot comparable: %v\n", c.Baseline.TaskID, err)
		b.WriteString("\nLimits\n")
		writeLimits(&b)
		b.WriteString("\nRecommendation: next experiment: the settings are not comparable\n")
		return b.String()
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Task: %s\n\n", c.Baseline.TaskID)
	b.WriteString("Settings\n")
	writeSettings(&b, "Baseline", c.Baseline.Settings)
	writeSettings(&b, "Candidate", c.Candidate.Settings)
	fmt.Fprintf(&b, "  Live: %s, connection %s\n", yesNo(c.Baseline.Settings.Live), orUnknown(c.Baseline.Settings.Connection))
	b.WriteString("\nQuality\n")
	writeQuality(&b, "Baseline", c.Baseline.Check)
	writeQuality(&b, "Candidate", c.Candidate.Check)
	b.WriteString("\nEffort\n")
	writeEffort(&b, "Baseline", c.Baseline)
	writeEffort(&b, "Candidate", c.Candidate)
	b.WriteString("\nUsage\n")
	writeUsage(&b, "Baseline", c.Baseline.Usage)
	writeUsage(&b, "Candidate", c.Candidate.Usage)
	b.WriteString("\nContext\n")
	writeContext(&b, "Baseline", c.Baseline.Context)
	writeContext(&b, "Candidate", c.Candidate.Context)
	b.WriteString("\nLimits\n")
	writeLimits(&b)
	fmt.Fprintf(&b, "\nRecommendation: %s\n", c.recommendation())
	return b.String()
}

// recommendation names the decision the evidence supports. A cheaper result
// that failed is never a win, and an adoption waits until the usage is
// complete enough to show what it costs.
func (c Comparison) recommendation() string {
	if err := c.Validate(); err != nil {
		return "next experiment: the settings are not comparable"
	}
	base, cand := c.Baseline, c.Candidate
	switch {
	case base.Check.Passed && !cand.Check.Passed:
		return "reject: the candidate failed a check the baseline passed"
	case !base.Check.Passed && !cand.Check.Passed:
		return "next experiment: neither trial passed"
	}
	if incompleteUsage(base.Usage) || incompleteUsage(cand.Usage) {
		return "next experiment: the usage is incomplete, so a saving is not proven"
	}
	baseTokens := usageTokens(base.Usage)
	candTokens := usageTokens(cand.Usage)
	if !base.Check.Passed && cand.Check.Passed {
		return "adopt: the candidate passed a check the baseline failed"
	}
	switch {
	case candTokens < baseTokens && cand.Corrections > base.Corrections:
		return "next experiment: the candidate used fewer tokens but needed more user correction"
	case candTokens < baseTokens:
		return "adopt: the candidate passed and used fewer tokens"
	case candTokens > baseTokens:
		return "reject: the candidate passed but used more tokens"
	}
	return "next experiment: no measurable difference"
}

// incompleteUsage reports whether a trial is missing usage evidence.
func incompleteUsage(u api.UsageState) bool {
	return u.Unknown > 0 || u.Incomplete > 0 || u.Totals.LowerBound
}

// usageTokens returns every observable token, including cache traffic.
func usageTokens(u api.UsageState) int {
	return u.Totals.Input + u.Totals.Output + u.Totals.CacheRead + u.Totals.CacheWrite
}

// writeSettings writes one result's reproducible settings.
func writeSettings(b *strings.Builder, name string, s Settings) {
	fmt.Fprintf(b, "  %s: code %s, runtime %s, model %s, effort %s, task set %s, tools %s\n",
		name, orUnknown(s.CodeVersion), orUnknown(s.Runtime), orUnknown(s.Model),
		orUnknown(s.Effort), orUnknown(s.TaskSet), orUnknown(s.Tools))
}

// writeQuality writes one result's independent check.
func writeQuality(b *strings.Builder, name string, c CheckResult) {
	if c.Passed {
		fmt.Fprintf(b, "  %s: passed\n", name)
		return
	}
	fmt.Fprintf(b, "  %s: failed: %s\n", name, strings.Join(c.Missed, "; "))
}

// writeEffort writes the turns, questions, corrections, and latency.
func writeEffort(b *strings.Builder, name string, r Result) {
	latency := r.Latency.Round(time.Millisecond).String()
	if !r.Settings.Live {
		latency = "unknown (fixture run)"
	}
	fmt.Fprintf(b, "  %s: %d turn(s), %d question(s), %d correction(s), latency %s\n",
		name, r.Turns, r.Questions, r.Corrections, latency)
}

// writeUsage writes the observable usage and its limits.
func writeUsage(b *strings.Builder, name string, u api.UsageState) {
	fmt.Fprintf(b, "  %s: input %d, output %d, cache read %d, cache write %d",
		name, u.Totals.Input, u.Totals.Output, u.Totals.CacheRead, u.Totals.CacheWrite)
	switch {
	case u.Unknown > 0:
		fmt.Fprintf(b, "; %d turn(s) unknown", u.Unknown)
	case u.Incomplete > 0:
		fmt.Fprintf(b, "; %d turn(s) incomplete", u.Incomplete)
	}
	if u.Totals.LowerBound {
		b.WriteString("; totals are a lower bound")
	}
	switch {
	case u.Totals.Priced:
		fmt.Fprintf(b, "; cost estimate $%.4f", u.Totals.Cost)
	case u.Totals.Input+u.Totals.Output > 0:
		b.WriteString("; cost unknown")
	}
	b.WriteString("\n")
	for _, n := range u.Notes {
		fmt.Fprintf(b, "    note: %s\n", n)
	}
}

// writeContext writes the context occupancy and its limits.
func writeContext(b *strings.Builder, name string, c api.ContextState) {
	o := c.Occupancy
	switch {
	case !o.Known:
		fmt.Fprintf(b, "  %s: occupancy unknown", name)
		if o.Reason != "" {
			fmt.Fprintf(b, " (%s)", o.Reason)
		}
	case o.Window > 0:
		fmt.Fprintf(b, "  %s: prompt %d of %d tokens", name, o.Tokens, o.Window)
	default:
		fmt.Fprintf(b, "  %s: prompt %d tokens, window unknown", name, o.Tokens)
	}
	b.WriteString("\n")
	for _, n := range c.Notes {
		fmt.Fprintf(b, "    note: %s\n", n)
	}
}

// orUnknown names an empty setting.
func orUnknown(s string) string {
	if s == "" {
		return "unknown"
	}
	return s
}
