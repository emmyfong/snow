package eval

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/emmyfong/snow/internal/convstore"
	"github.com/emmyfong/snow/internal/provider"
	"github.com/emmyfong/snow/internal/provider/providertest"
	"github.com/emmyfong/snow/internal/usage"
	"github.com/emmyfong/snow/pkg/api"
)

// runtimeConversation is one external runtime agent's conversation.
func runtimeConversation(records ...convstore.Record) *convstore.Conversation {
	return &convstore.Conversation{
		Meta: convstore.Meta{ID: "conv", Folder: "/work", Model: "claude-sonnet-4-5",
			Runtime: &convstore.RuntimeMeta{Kind: "claude-code", Connection: "cc"}},
		Records: records,
	}
}

// runtimeEvent turns one runtime display event into a record.
func runtimeEvent(t *testing.T, e api.ChatEvent) convstore.Record {
	t.Helper()
	b, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	return &convstore.RuntimeEvent{At: evalAt, Display: b}
}

// cumulativeUsage returns one runtime session snapshot.
func cumulativeUsage(input, output int, cost float64) *api.ChatUsage {
	return &api.ChatUsage{
		Requested: "claude-sonnet-4-5", Input: input, Output: output,
		Cost: cost, Priced: true, Cumulative: true, Scope: "main-agent",
	}
}

// TestTrialUsageNoDoubleCount covers cumulative usage updates and multiple
// participating agents. A repeated snapshot replaces the session total, and
// each separate conversation adds once.
func TestTrialUsageNoDoubleCount(t *testing.T) {
	t.Run("direct loop replaces repeated usage", func(t *testing.T) {
		fake := providertest.New("fake",
			providertest.Reply{Events: []provider.Event{
				&provider.TextDelta{Text: "Working."},
				&provider.Usage{Input: 100, Output: 10},
				&provider.Usage{Input: 200, Output: 20},
				&provider.ToolUse{ID: "edit-1", Name: "edit",
					Input: json.RawMessage(`{"path":"main.go","old":"const greeting = \"hello\"","new":"const greeting = \"hello, snow\""}`)},
				&provider.Stop{Reason: provider.StopToolUse},
			}},
			providertest.Reply{Events: []provider.Event{
				&provider.Start{Model: "model-1"},
				&provider.TextDelta{Text: "Done."},
				&provider.Usage{Input: 50, Output: 5},
				&provider.Stop{Reason: provider.StopEndTurn},
			}},
		)
		r := Runner{
			Provider: fake,
			Model:    "fake/model-1",
			Settings: Settings{CodeVersion: "test", TaskSet: "v1", Tools: "builtin"},
			Timeout:  10 * time.Second,
		}
		res, err := r.Run(context.Background(), smallEditTask())
		if err != nil {
			t.Fatal(err)
		}
		if res.Usage.Totals.Input != 250 || res.Usage.Totals.Output != 25 {
			t.Fatalf("totals %+v; want the last value of each reply added once", res.Usage.Totals)
		}
	})

	t.Run("runtime cumulative snapshot replaces", func(t *testing.T) {
		conv := runtimeConversation(
			runtimeEvent(t, api.ChatEvent{Kind: api.ChatEventTurnStarted, Turn: 1, Text: "one"}),
			runtimeEvent(t, api.ChatEvent{Kind: api.ChatEventUsage, Usage: cumulativeUsage(100, 10, 0.10)}),
			runtimeEvent(t, api.ChatEvent{Kind: api.ChatEventTurnEnded, Turn: 1, Reason: api.ChatEndDone}),
			runtimeEvent(t, api.ChatEvent{Kind: api.ChatEventTurnStarted, Turn: 2, Text: "two"}),
			runtimeEvent(t, api.ChatEvent{Kind: api.ChatEventUsage, Usage: cumulativeUsage(200, 20, 0.25)}),
			runtimeEvent(t, api.ChatEvent{Kind: api.ChatEventTurnEnded, Turn: 2, Reason: api.ChatEndDone}),
			// The runtime may repeat its session estimate after the turn.
			runtimeEvent(t, api.ChatEvent{Kind: api.ChatEventUsage, Usage: cumulativeUsage(200, 20, 0.25)}),
		)
		st := usage.Account(conv)
		if st.Totals.Input != 300 || st.Totals.Output != 30 {
			t.Fatalf("totals %+v; want each turn counted once", st.Totals)
		}
		if math.Abs(st.Totals.Cost-0.25) > 1e-9 {
			t.Fatalf("cost %v; want the session estimate 0.25, not the sum", st.Totals.Cost)
		}
		if !strings.Contains(strings.Join(st.Notes, " "), "Subagent usage is not reported") {
			t.Fatalf("notes %v; want the child-agent limit labelled", st.Notes)
		}

		// A second participating agent is a separate conversation, so its
		// totals add once.
		other := runtimeConversation(
			runtimeEvent(t, api.ChatEvent{Kind: api.ChatEventTurnStarted, Turn: 1, Text: "other"}),
			runtimeEvent(t, api.ChatEvent{Kind: api.ChatEventUsage, Usage: cumulativeUsage(50, 5, 0.05)}),
			runtimeEvent(t, api.ChatEvent{Kind: api.ChatEventTurnEnded, Turn: 1, Reason: api.ChatEndDone}),
		)
		total := TotalUsage([]Result{{Usage: st}, {Usage: usage.Account(other)}})
		if total.Totals.Input != 350 || total.Totals.Output != 35 {
			t.Fatalf("total %+v; want both agents counted once", total.Totals)
		}
		if math.Abs(total.Totals.Cost-0.30) > 1e-9 {
			t.Fatalf("total cost %v; want 0.30", total.Totals.Cost)
		}
	})
}
