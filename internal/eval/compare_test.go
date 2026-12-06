package eval

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/exp/golden"

	"github.com/emmyfong/snow/pkg/api"
)

// comparisonSettings returns settings a comparison holds constant.
func comparisonSettings() Settings {
	return Settings{
		CodeVersion: "abc1234",
		Runtime:     "direct",
		Model:       "fake/model-1",
		Effort:      "medium",
		TaskSet:     "v1",
		Tools:       "builtin",
	}
}

// resultWith returns one trial result with the given outcome and usage.
func resultWith(settings Settings, passed bool, missed []string, input, output int) Result {
	return Result{
		TaskID:   "small-edit",
		Settings: settings,
		Check:    CheckResult{Passed: passed, Missed: missed},
		Usage: api.UsageState{Turns: 1, Totals: api.UsageTotals{
			Input: input, Output: output,
		}},
		Latency: 2 * time.Second,
	}
}

// TestComparisonRejectsMismatchedSettings flags comparisons with changed
// runtime, model, task, or other settings that the experiment did not
// declare.
func TestComparisonRejectsMismatchedSettings(t *testing.T) {
	base := comparisonSettings()
	tests := []struct {
		name      string
		candidate Settings
		taskID    string
		changed   []Change
		want      string
	}{
		{
			name:      "model changed without declaration",
			candidate: func() Settings { s := base; s.Model = "fake/model-2"; return s }(),
			changed:   nil,
			want:      "model differs",
		},
		{
			name:      "runtime changed without declaration",
			candidate: func() Settings { s := base; s.Runtime = "claude-code"; return s }(),
			changed:   nil,
			want:      "runtime differs",
		},
		{
			name:      "task set changed",
			candidate: func() Settings { s := base; s.TaskSet = "v2"; return s }(),
			changed:   nil,
			want:      "task set differs",
		},
		{
			name:      "task changed",
			candidate: base,
			taskID:    "large-log",
			want:      "candidate task",
		},
		{
			name:      "declared change did not happen",
			candidate: base,
			changed:   []Change{ChangeModel},
			want:      "model did not change",
		},
		{
			name:      "declared change is not the one that happened",
			candidate: func() Settings { s := base; s.Model = "fake/model-2"; return s }(),
			changed:   []Change{ChangeEffort},
			want:      "model differs",
		},
		{
			name:      "live mode changed",
			candidate: func() Settings { s := base; s.Live = true; s.Connection = "cc"; return s }(),
			want:      "live mode differs",
		},
		{
			name:      "connection changed",
			candidate: func() Settings { s := base; s.Live = true; s.Connection = "other"; return s }(),
			want:      "connection differs",
		},
		{
			name:      "declared model change",
			candidate: func() Settings { s := base; s.Model = "fake/model-2"; return s }(),
			changed:   []Change{ChangeModel},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			candidateTask := tt.taskID
			if candidateTask == "" {
				candidateTask = "small-edit"
			}
			c := Comparison{
				Baseline:  resultWith(base, true, nil, 100, 10),
				Candidate: resultWith(tt.candidate, true, nil, 100, 10),
				Changed:   tt.changed,
			}
			c.Candidate.TaskID = candidateTask
			err := c.Validate()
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

// TestComparisonUnknownUsage does not convert missing fields to zero and
// does not call an incomplete saving a win.
func TestComparisonUnknownUsage(t *testing.T) {
	settings := comparisonSettings()
	base := resultWith(settings, true, nil, 100, 10)
	candidate := resultWith(settings, true, nil, 50, 5)
	candidate.Usage.Unknown = 1
	candidate.Usage.Totals.LowerBound = true

	c := Comparison{Baseline: base, Candidate: candidate}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	report := c.Report()
	for _, want := range []string{
		"1 turn(s) unknown",
		"totals are a lower bound",
		"next experiment: the usage is incomplete",
	} {
		if !strings.Contains(report, want) {
			t.Fatalf("report does not contain %q:\n%s", want, report)
		}
	}
	if strings.Contains(report, "adopt: the candidate passed and used fewer tokens") {
		t.Fatalf("report recommends a saving from incomplete usage:\n%s", report)
	}
}

// TestReportCheaperButWrong proves a cheaper candidate that failed is
// rejected, not adopted for its token count.
func TestReportCheaperButWrong(t *testing.T) {
	settings := comparisonSettings()
	base := resultWith(settings, true, nil, 100, 10)
	candidate := resultWith(settings, false,
		[]string{"main.go does not match the expected content"}, 20, 2)

	c := Comparison{Baseline: base, Candidate: candidate}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	report := c.Report()
	for _, want := range []string{
		"reject: the candidate failed a check the baseline passed",
		"main.go does not match the expected content",
	} {
		if !strings.Contains(report, want) {
			t.Fatalf("report does not contain %q:\n%s", want, report)
		}
	}
	if strings.Contains(report, "adopt") {
		t.Fatalf("report adopted a failed candidate:\n%s", report)
	}
}

// TestComparisonCorrectionEffort does not call a cheaper candidate a win
// when it needed more user correction.
func TestComparisonCorrectionEffort(t *testing.T) {
	settings := comparisonSettings()
	base := resultWith(settings, true, nil, 100, 10)
	candidate := resultWith(settings, true, nil, 50, 5)
	candidate.Turns = 3
	candidate.Corrections = 2

	c := Comparison{Baseline: base, Candidate: candidate}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	report := c.Report()
	if !strings.Contains(report, "next experiment: the candidate used fewer tokens but needed more user correction") {
		t.Fatalf("report does not flag correction effort:\n%s", report)
	}
	if strings.Contains(report, "adopt: the candidate passed and used fewer tokens") {
		t.Fatalf("report adopted a candidate that needed more correction:\n%s", report)
	}
}

// TestComparisonNoAdoptOnIncompleteUsage does not adopt a candidate that
// fixes a failed check while its usage is unknown.
func TestComparisonNoAdoptOnIncompleteUsage(t *testing.T) {
	settings := comparisonSettings()
	base := resultWith(settings, false, []string{"did not ask"}, 100, 10)
	candidate := resultWith(settings, true, nil, 50, 5)
	candidate.Usage.Unknown = 1
	candidate.Usage.Totals.LowerBound = true

	c := Comparison{Baseline: base, Candidate: candidate}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	report := c.Report()
	if strings.Contains(report, "Recommendation: adopt") {
		t.Fatalf("report adopted a candidate with unknown usage:\n%s", report)
	}
	if !strings.Contains(report, "next experiment: the usage is incomplete") {
		t.Fatalf("report does not name incomplete usage:\n%s", report)
	}
}

// TestComparisonCountsCacheTokens does not call a candidate cheaper when its
// cache traffic is higher.
func TestComparisonCountsCacheTokens(t *testing.T) {
	settings := comparisonSettings()
	base := resultWith(settings, true, nil, 100, 10)
	candidate := resultWith(settings, true, nil, 50, 5)
	candidate.Usage.Totals.CacheRead = 10000
	candidate.Usage.Totals.CacheWrite = 10000

	c := Comparison{Baseline: base, Candidate: candidate}
	report := c.Report()
	if strings.Contains(report, "used fewer tokens") {
		t.Fatalf("report ignored cache tokens:\n%s", report)
	}
	if !strings.Contains(report, "reject: the candidate passed but used more tokens") {
		t.Fatalf("report does not reject the higher total:\n%s", report)
	}
}

// TestComparisonReportRejectsMismatchedSettings does not recommend anything
// for settings that are not comparable.
func TestComparisonReportRejectsMismatchedSettings(t *testing.T) {
	changed := comparisonSettings()
	changed.Model = "other/model"
	c := Comparison{
		Baseline:  resultWith(comparisonSettings(), true, nil, 100, 10),
		Candidate: resultWith(changed, true, nil, 50, 5),
	}
	report := c.Report()
	if !strings.Contains(report, "Not comparable") {
		t.Fatalf("report does not mark the settings as incomparable:\n%s", report)
	}
	if strings.Contains(report, "Recommendation: adopt") {
		t.Fatalf("report recommended an incomparable candidate:\n%s", report)
	}
}

// TestSampleReportCheaperButWrong keeps one readable sample of a cheaper
// candidate that failed.
func TestSampleReportCheaperButWrong(t *testing.T) {
	settings := comparisonSettings()
	settings.Live = true
	settings.Connection = "claude-code-work"
	base := resultWith(settings, true, nil, 12000, 900)
	base.Latency = 3 * time.Second
	base.Questions = 1
	base.Turns = 3
	candidate := resultWith(settings, false,
		[]string{"the final answer did not name line 4800"}, 4000, 300)
	candidate.Latency = 2 * time.Second
	candidate.Turns = 2

	c := Comparison{Baseline: base, Candidate: candidate, Changed: []Change{ChangeCode}}
	c.Baseline.TaskID = "large-log"
	c.Candidate.TaskID = "large-log"
	c.Baseline.Settings.CodeVersion = "base123"
	c.Candidate.Settings.CodeVersion = "cand456"
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	golden.RequireEqual(t, c.Report())
}
