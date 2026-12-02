package clauderuntime

import (
	"fmt"
	"strings"

	"github.com/emmyfong/snow/pkg/api"
)

func skillInput(input api.ChatInput) bool {
	return (input.Kind == api.ChatInputMessage || input.Kind == api.ChatInputSendNow) && strings.HasPrefix(input.Text, "/skill:")
}

func (s *conversationState) projectSkillCommand(text string) (string, error) {
	if s.worker != nil {
		if client := s.worker.client.Load(); client != nil {
			return Invoke(Supported(), client.skills, text)
		}
	}
	return "", fmt.Errorf("%w: start a Claude chat before invoking a project skill", ErrSkillUnavailable)
}

// skillAvailable uses only the current process's init event. Folder discovery
// cannot prove that a command is loaded or that users may invoke it.
func (s *conversationState) skillAvailable(command string) error {
	if s.worker == nil || s.restart || s.snapshot.Running || s.snapshot.Runtime == nil || s.skillSession == "" || s.skillSession != s.snapshot.Runtime.Session {
		return fmt.Errorf("%w: skill commands need an idle, already started Claude session; Snow sends no discovery prompt", ErrSkillUnavailable)
	}
	name := strings.TrimPrefix(command, "/")
	skills, commands := 0, 0
	for _, value := range s.skillNames {
		if value == name {
			skills++
		}
	}
	for _, value := range s.skillCommands {
		if value == name {
			commands++
		}
	}
	if skills > 1 || commands > 1 {
		return fmt.Errorf("%w: the runtime advertised more than one %q", ErrSkillAmbiguous, name)
	}
	if skills != 1 || commands != 1 {
		return fmt.Errorf("%w: this runtime did not advertise %q as a user-invocable skill", ErrSkillUnavailable, name)
	}
	return nil
}
