package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// peerListMax bounds the list so it fits the model's context.
const peerListMax = 50

type listAgentsTool struct{}

func init() { register(listAgentsTool{}) }

func (listAgentsTool) Def() Def {
	return Def{
		Name:        "list_agents",
		Description: "List the other Snow agents in this session that you can message, with their IDs and folders.",
		Schema:      schema(map[string]any{}),
	}
}

func (listAgentsTool) Run(ctx context.Context, env Env, raw json.RawMessage) (string, error) {
	if env.Messages == nil || env.Sender == "" {
		return "", ErrNoMessages
	}
	var in struct{}
	if err := input(raw, &in); err != nil {
		return "", err
	}
	peers, err := env.Messages.Peers(ctx, env.Sender)
	if err != nil {
		return "", err
	}
	if len(peers) == 0 {
		return "No other agents are in this session.", nil
	}
	var b strings.Builder
	for i, p := range peers {
		if i >= peerListMax {
			fmt.Fprintf(&b, "[cut: %d more agents]\n", len(peers)-i)
			break
		}
		fmt.Fprintf(&b, "%s  %s  %s", p.ID, p.Name, p.Kind)
		if p.Folder != "" {
			fmt.Fprintf(&b, "  %s", p.Folder)
		}
		if !p.Receives {
			fmt.Fprintf(&b, "  cannot receive: %s", p.Reason)
		}
		b.WriteByte('\n')
	}
	return b.String(), nil
}
