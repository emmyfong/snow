package eval

import (
	"encoding/json"
	"time"

	"github.com/emmyfong/snow/internal/provider"
	"github.com/emmyfong/snow/internal/provider/providertest"
)

var evalAt = time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)

// toolReply scripts one tool call with observable usage.
func toolReply(id, name, input string) providertest.Reply {
	return providertest.Reply{Events: []provider.Event{
		&provider.TextDelta{Text: "Working."},
		&provider.ToolUse{ID: id, Name: name, Input: json.RawMessage(input)},
		&provider.Usage{Input: 100, Output: 10},
		&provider.Stop{Reason: provider.StopToolUse},
	}}
}

// textReply scripts a final answer with observable usage.
func textReply(text string) providertest.Reply {
	return providertest.Reply{Events: []provider.Event{
		&provider.Start{Model: "model-1-20261204"},
		&provider.TextDelta{Text: text},
		&provider.Usage{Input: 10, Output: 2},
		&provider.Stop{Reason: provider.StopEndTurn},
	}}
}
