package chat

import (
	"testing"

	tea "charm.land/bubbletea/v2"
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
