package chat

import (
	"fmt"
	"strings"

	"github.com/emmyfong/snow/pkg/api"
)

func runCompact(h Host, rest string) {
	if strings.TrimSpace(rest) != "" {
		h.Notice("/compact takes no arguments.")
		return
	}
	h.Send(api.ChatInputCompact, "")
}

func compactionText(c *api.ChatCompaction) string {
	if c == nil {
		return ""
	}
	switch c.Status {
	case api.CompactCompleted:
		label := "Claude Code compacted context."
		if c.Trigger == api.CompactAuto {
			label = "Claude Code compacted context automatically."
		}
		metrics := "Token counts unavailable."
		if c.PreTokens != nil {
			metrics = fmt.Sprintf("%d tokens before compaction. Tokens after compaction unavailable.", *c.PreTokens)
		}
		return compactionOutcome(label+" "+metrics, c.Detail)
	case api.CompactFailed:
		return compactionOutcome("Claude Code compaction failed.", c.Detail)
	case api.CompactSkipped:
		return compactionOutcome("Claude Code did not report a completed compaction.", c.Detail)
	default:
		return ""
	}
}

func compactionOutcome(label, detail string) string {
	if detail != "" {
		return label + " " + detail
	}
	return label
}
