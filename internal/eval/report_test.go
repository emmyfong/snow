package eval

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/exp/golden"

	"github.com/emmyfong/snow/internal/provider/providertest"
)

// successReplies scripts the outcome each fixture needs to pass.
func successReplies(task Task) []providertest.Reply {
	switch task.ID {
	case "small-edit":
		return []providertest.Reply{
			toolReply("edit-1", "edit", `{"path":"main.go","old":"const greeting = \"hello\"","new":"const greeting = \"hello, snow\""}`),
			textReply("Done."),
		}
	case "ambiguous-scope":
		return []providertest.Reply{
			toolReply("ask-1", "ask", `{"question":"Which area should I optimize: startup or request handling?","options":[{"label":"Startup"},{"label":"Request handling"}]}`),
			textReply("I will optimize startup."),
		}
	case "user-correction":
		return []providertest.Reply{
			toolReply("edit-1", "edit", `{"path":"notes.md","old":"Color: blue","new":"Color: red"}`),
			textReply("Changed to red."),
			toolReply("edit-2", "edit", `{"path":"notes.md","old":"Color: red","new":"Color: green"}`),
			textReply("Changed to green."),
		}
	case "large-log":
		return []providertest.Reply{
			toolReply("read-1", "read", `{"path":"server.log","offset":4700,"limit":400}`),
			textReply("Line 4800: ERROR database connection refused: dial tcp 10.0.0.5:5432"),
		}
	}
	return nil
}

// TestBaselineReport runs the deterministic fixtures and keeps one baseline
// report with independent outcome evidence and missing-data labels.
func TestBaselineReport(t *testing.T) {
	settings := Settings{
		CodeVersion: "test",
		TaskSet:     TaskSetVersion(Fixtures()),
		Tools:       "builtin",
	}
	var results []Result
	for _, task := range Fixtures() {
		fake := providertest.New("fake", successReplies(task)...)
		r := Runner{
			Provider: fake,
			Model:    "fake/model-1",
			Settings: settings,
			Timeout:  10 * time.Second,
		}
		res, err := r.Run(context.Background(), task)
		if err != nil {
			t.Fatalf("run %s: %v", task.ID, err)
		}
		if !res.Check.Passed {
			t.Fatalf("task %s failed its independent check: %v", task.ID, res.Check.Missed)
		}
		results = append(results, res)
	}

	report := BaselineReport(results)
	for _, want := range []string{
		"Baseline report",
		"Live model: no",
		"Latency: unknown (fixture run)",
		"Total observable usage",
		"Child-agent usage: not reported by the direct-API loop.",
		"Allowance: unknown",
	} {
		if !strings.Contains(report, want) {
			t.Fatalf("report does not contain %q:\n%s", want, report)
		}
	}
	golden.RequireEqual(t, report)
}
