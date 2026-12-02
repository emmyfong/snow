package clauderuntime

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/emmyfong/snow/pkg/api"
)

func TestRuntimeSkillDispatchEvidence(t *testing.T) {
	for _, tt := range []struct {
		name                   string
		skills, commands       []string
		live, restart, running bool
		want                   error
	}{
		{"available", []string{"demo"}, []string{"demo"}, true, false, false, nil},
		{"first turn", nil, nil, false, false, false, ErrSkillUnavailable},
		{"unadvertised", nil, []string{"demo"}, true, false, false, ErrSkillUnavailable},
		{"not user invocable", []string{"demo"}, nil, true, false, false, ErrSkillUnavailable},
		{"duplicate", []string{"demo", "demo"}, []string{"demo"}, true, false, false, ErrSkillAmbiguous},
		{"restart", []string{"demo"}, []string{"demo"}, true, true, false, ErrSkillUnavailable},
		{"busy", []string{"demo"}, []string{"demo"}, true, false, true, ErrSkillUnavailable},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := &conversationState{snapshot: api.ChatSnapshot{Runtime: &api.RuntimeInfo{Session: "same"}, Running: tt.running}, restart: tt.restart, skillSession: "same", skillNames: tt.skills, skillCommands: tt.commands}
			if tt.live {
				s.worker = &runWorker{}
			}
			err := s.skillAvailable("/demo")
			if !errors.Is(err, tt.want) {
				t.Fatalf("available=%v want %v", err, tt.want)
			}
		})
	}
}
func TestRuntimeSkillInvokeOnce(t *testing.T) {
	receipt := filepath.Join(t.TempDir(), "prompts")
	t.Setenv("SNOW_TEST_PROMPT_RECEIPT", receipt)
	h := newConversationHarness(t, "conversation-skills")
	project := t.TempDir()
	writeSkill(t, project, "demo", "demo")
	h.c.skillCatalog = func() ([]Skill, error) { return Skills("", project) }
	if err := h.c.Input(api.ChatInput{Kind: api.ChatInputMessage, Text: "/skill:demo"}); !errors.Is(err, ErrSkillUnavailable) {
		t.Fatalf("first turn invocation=%v", err)
	}
	if h.starts.Load() != 0 {
		t.Fatal("invocation probed a new runtime")
	}
	sendConversation(t, h.c, api.ChatInput{Kind: api.ChatInputMessage, Text: "ordinary request"})
	waitConversation(t, h.c, func(s api.ChatSnapshot) bool { return s.Turn == 1 && !s.Running })
	sendConversation(t, h.c, api.ChatInput{Kind: api.ChatInputMessage, Text: "/skill:demo"})
	waitConversation(t, h.c, func(s api.ChatSnapshot) bool { return s.Turn == 2 && !s.Running })
	data, err := os.ReadFile(receipt)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "ordinary request\n/demo\n" {
		t.Fatalf("runtime prompts=%q", data)
	}
	found := false
drain:
	for {
		select {
		case event := <-h.events:
			if event.Kind == api.ChatEventTurnStarted && event.Text == "/skill:demo" {
				found = true
			}
		default:
			break drain
		}
	}
	if !found {
		t.Fatal("original user invocation was not preserved")
	}
	h.c.skillCatalog = func() ([]Skill, error) { return []Skill{{Name: "demo", Source: "a"}, {Name: "demo", Source: "b"}}, nil }
	if err := h.c.Input(api.ChatInput{Kind: api.ChatInputMessage, Text: "/skill:demo"}); !errors.Is(err, ErrSkillAmbiguous) {
		t.Fatalf("ambiguous source accepted: %v", err)
	}
	h.c.skillCatalog = func() ([]Skill, error) { return nil, ErrSkillUnavailable }
	if err := h.c.Input(api.ChatInput{Kind: api.ChatInputMessage, Text: "/skill:demo"}); !errors.Is(err, ErrSkillUnavailable) {
		t.Fatalf("unverified source accepted: %v", err)
	}
	data, err = os.ReadFile(receipt)
	if err != nil || string(data) != "ordinary request\n/demo\n" {
		t.Fatalf("unsupported input sent: %q %v", data, err)
	}
	if h.starts.Load() != 1 {
		t.Fatal("invocation changed the live runtime")
	}
	h.c.skillCatalog = func() ([]Skill, error) { return Skills("", project) }
	sendConversation(t, h.c, api.ChatInput{Kind: api.ChatInputInterrupt})
	waitConversation(t, h.c, func(s api.ChatSnapshot) bool { return s.State == api.ChatStateStopped })
	if err := h.c.Input(api.ChatInput{Kind: api.ChatInputMessage, Text: "/skill:demo"}); !errors.Is(err, ErrSkillUnavailable) && !strings.Contains(err.Error(), "stopping") {
		t.Fatalf("stale invocation=%v", err)
	}
}

func TestRuntimeSkillCommandChangeInvalidatesEvidence(t *testing.T) {
	receipt := filepath.Join(t.TempDir(), "prompts")
	t.Setenv("SNOW_TEST_PROMPT_RECEIPT", receipt)
	h := newConversationHarness(t, "conversation-skills-changed")
	project := t.TempDir()
	writeSkill(t, project, "demo", "demo")
	h.c.skillCatalog = func() ([]Skill, error) { return Skills("", project) }
	sendConversation(t, h.c, api.ChatInput{Kind: api.ChatInputMessage, Text: "ordinary request"})
	waitConversation(t, h.c, func(s api.ChatSnapshot) bool { return s.Turn == 1 && !s.Running })
	if err := h.c.Input(api.ChatInput{Kind: api.ChatInputMessage, Text: "/skill:demo"}); !errors.Is(err, ErrSkillUnavailable) {
		t.Fatalf("stale command evidence accepted: %v", err)
	}
	data, err := os.ReadFile(receipt)
	if err != nil || string(data) != "ordinary request\n" {
		t.Fatalf("unexpected prompt %q %v", data, err)
	}
}
