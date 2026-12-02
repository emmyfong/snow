package runtimetest

import (
	"encoding/json"
	"os"
)

// skillConversation advertises commands only after an ordinary user message.
// The receipt proves the exact SDK user messages, without any model request.
func skillConversation(p Peer, mode string) {
	for {
		message := p.Read()
		if string(message["type"]) == `"control_request"` {
			p.Ack(message)
			continue
		}
		if string(message["type"]) != `"user"` {
			os.Exit(8)
		}
		var prompt struct {
			Content string `json:"content"`
		}
		if json.Unmarshal(message["message"], &prompt) != nil {
			os.Exit(8)
		}
		file, err := os.OpenFile(os.Getenv("SNOW_TEST_PROMPT_RECEIPT"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			os.Exit(8)
		}
		_, writeErr := file.WriteString(prompt.Content + "\n")
		closeErr := file.Close()
		if writeErr != nil || closeErr != nil {
			os.Exit(8)
		}
		p.Write(map[string]any{"type": "system", "subtype": "init", "session_id": "backend-session", "skills": []string{"snow-project:demo"}, "slash_commands": []string{"snow-project:demo"}})
		if mode == "conversation-skills-changed" {
			p.Write(map[string]any{"type": "system", "subtype": "commands_changed", "slash_commands": []string{}})
		}
		p.Write(map[string]string{"type": "system", "subtype": "session_state_changed", "state": "running"})
		p.Write(map[string]any{"type": "result", "session_id": "backend-session", "subtype": "success", "result": "done"})
		p.Write(map[string]string{"type": "system", "subtype": "session_state_changed", "state": "idle"})
	}
}
