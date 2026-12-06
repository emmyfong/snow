package chat

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/emmyfong/snow/pkg/api"
)

func TestCompactCommandSendsControl(t *testing.T) {
	m, _ := newChat(80, 24)
	typeText(m, "/compact")
	if in := m.Key(key(tea.KeyEnter, 0, "")); in == nil ||
		in.Kind != api.ChatInputCompact || in.Text != "" {
		t.Fatalf("compact command sent %+v", in)
	}
}

func TestCompletedCompactionShowsLaterError(t *testing.T) {
	m, _ := newChat(80, 24)
	m.Event(ev(api.ChatEvent{Kind: api.ChatEventCompaction, Compaction: &api.ChatCompaction{
		Trigger: api.CompactManual, Status: api.CompactCompleted, Detail: "Claude Code stopped before returning a final result.",
	}}))
	got := strings.Join(strings.Fields(screen(m)), " ")
	if !strings.Contains(got, "Claude Code compacted context. Token counts unavailable. Claude Code stopped before returning a final result.") {
		t.Fatalf("missing completion and later error in %q", got)
	}
}

func TestAutomaticCompactionGolden(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {120, 40}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			m, _ := newChat(size[0], size[1])
			m.Snapshot(&api.ChatSnapshot{Pane: 2, Agent: "c1", Conversation: "c1", Model: "claude-code/default",
				State: api.ChatStateIdle, Runtime: &api.RuntimeInfo{Kind: "claude-code"}})
			oneTurn(m, 1, "Implement the export.", "I will add the export.")
			oneTurn(m, 2, "Correction: export JSON.", "I will use JSON.")
			tokens := 3456
			for _, count := range []*int{&tokens, nil} {
				m.Event(ev(api.ChatEvent{Kind: api.ChatEventCompaction, Compaction: &api.ChatCompaction{
					Trigger: api.CompactAuto, Status: api.CompactCompleted, PreTokens: count,
				}}))
			}
			golden.RequireEqual(t, strings.Join(m.View(), "\n"))
		})
	}
}
