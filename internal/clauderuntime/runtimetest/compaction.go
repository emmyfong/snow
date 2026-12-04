package runtimetest

import (
	"encoding/json"
	"os"
)

const compactSession = "backend-session"

func compactConversation(p Peer, mode string) {
	p.ack(p.Read(), []map[string]string{{"name": "compact"}})
	submitted := false
	for {
		input := p.Read()
		switch string(input["type"]) {
		case `"control_request"`:
			p.Ack(input)
		case `"user"`:
			var prompt struct {
				Content string `json:"content"`
			}
			if json.Unmarshal(input["message"], &prompt) != nil {
				os.Exit(3)
			}
			if prompt.Content == "/compact" {
				if !submitted || string(input["session_id"]) != `"backend-session"` {
					os.Exit(3)
				}
				compactResult(p, mode)
				continue
			}
			p.Write(map[string]string{"type": "system", "subtype": "init", "session_id": compactSession})
			p.Write(map[string]string{"type": "system", "subtype": "session_state_changed", "state": "running"})
			p.Write(map[string]string{"type": "result", "subtype": "success", "session_id": compactSession, "result": "Understood."})
			p.Write(map[string]string{"type": "system", "subtype": "session_state_changed", "state": "idle"})
			submitted = true
		}
	}
}

func compactResult(p Peer, mode string) {
	result := map[string]any{"type": "result", "subtype": "success", "session_id": compactSession}
	switch mode {
	case "conversation-compact-short":
		result["result"] = "Not enough messages to compact."
	case "conversation-compact-error":
		result["subtype"], result["is_error"], result["result"] = "error_during_execution", true, "Could not compact."
	default:
		p.Write(compactBoundary("manual", "compact-manual-1", 2345))
	}
	p.Write(result)
}

func compactBoundary(trigger, id string, tokens int) map[string]any {
	return map[string]any{
		"type": "system", "subtype": "compact_boundary", "session_id": compactSession, "uuid": id,
		"compact_metadata": map[string]any{"trigger": trigger, "pre_tokens": tokens},
	}
}
