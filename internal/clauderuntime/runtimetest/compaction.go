package runtimetest

import (
	"encoding/json"
	"os"
)

const compactSession = "backend-session"

func compactConversation(p Peer, mode string) {
	p.ack(p.Read(), []map[string]string{{"name": "compact"}})
	turn := 0
	waiting := false
	for {
		input := p.Read()
		switch string(input["type"]) {
		case `"control_request"`:
			p.Ack(input)
		case `"control_response"`:
			if !waiting {
				os.Exit(4)
			}
			var reply struct {
				RequestID string `json:"request_id"`
				Response  struct {
					Behavior string `json:"behavior"`
					Input    struct {
						Answers map[string]string `json:"answers"`
					} `json:"updatedInput"`
				} `json:"response"`
			}
			if json.Unmarshal(input["response"], &reply) != nil || reply.RequestID != "compact-choice" ||
				reply.Response.Behavior != "allow" || reply.Response.Input.Answers["Which format?"] != "JSON" {
				os.Exit(4)
			}
			waiting = false
			compactTurnResult(p)
		case `"user"`:
			var prompt struct {
				Content string `json:"content"`
			}
			if json.Unmarshal(input["message"], &prompt) != nil {
				os.Exit(3)
			}
			if prompt.Content == "/compact" {
				if waiting || turn == 0 || string(input["session_id"]) != `"backend-session"` {
					os.Exit(3)
				}
				compactResult(p, mode)
				continue
			}
			turn++
			p.Write(map[string]string{"type": "system", "subtype": "init", "session_id": compactSession})
			p.Write(map[string]string{"type": "system", "subtype": "session_state_changed", "state": "running"})
			if prompt.Content == "Correction: export JSON." {
				waiting = true
				p.Permission("compact-choice", "AskUserQuestion", map[string]any{"questions": []map[string]any{
					{"question": "Which format?", "options": []map[string]string{{"label": "JSON"}, {"label": "CSV"}}},
				}})
				if mode == "conversation-compact-auto" {
					automaticCompaction(p)
				}
				continue
			}
			compactTurnResult(p)
		}
	}
}

func automaticCompaction(p Peer) {
	boundary := compactBoundary("auto", "compact-auto-1", 3456)
	boundary["session_id"] = "foreign-session"
	p.Write(boundary)
	boundary["session_id"] = compactSession
	boundary["parent_tool_use_id"] = "child-tool"
	p.Write(boundary)
	delete(boundary, "parent_tool_use_id")
	p.Write(boundary)
	p.Write(boundary)
}

func compactTurnResult(p Peer) {
	p.Write(map[string]string{"type": "result", "subtype": "success", "session_id": compactSession, "result": "Understood."})
	p.Write(map[string]string{"type": "system", "subtype": "session_state_changed", "state": "idle"})
}

func compactResult(p Peer, mode string) {
	result := map[string]any{"type": "result", "subtype": "success", "session_id": compactSession}
	boundary := compactBoundary("manual", "compact-manual-1", 2345)
	switch mode {
	case "conversation-compact-short":
		result["result"] = "Not enough messages to compact."
	case "conversation-compact-error", "conversation-compact-boundary-error", "conversation-compact-boundary-exit":
		if mode != "conversation-compact-error" {
			p.Write(boundary)
			p.Write(boundary)
		}
		if mode == "conversation-compact-boundary-exit" {
			os.Exit(0)
		}
		result["subtype"], result["is_error"], result["result"] = "error_during_execution", true, "Could not compact."
	default:
		p.Write(boundary)
	}
	p.Write(result)
}

func compactBoundary(trigger, id string, tokens int) map[string]any {
	return map[string]any{
		"type": "system", "subtype": "compact_boundary", "session_id": compactSession, "uuid": id,
		"compact_metadata": map[string]any{"trigger": trigger, "pre_tokens": tokens},
	}
}
