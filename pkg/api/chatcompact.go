package api

// ChatCompaction records what an external runtime reported about compaction.
type ChatCompaction struct {
	ID        string `json:"id,omitempty"` // opaque boundary identity
	Trigger   string `json:"trigger"`      // one of CompactManual or CompactAuto
	Status    string `json:"status"`
	PreTokens *int   `json:"preTokens,omitempty"` // absent when the runtime omitted it
	Detail    string `json:"detail,omitempty"`
}

// Trigger and status values for a ChatCompaction.
const (
	CompactManual    = "manual"
	CompactAuto      = "auto"
	CompactStarted   = "started"
	CompactCompleted = "completed"
	CompactSkipped   = "skipped"
	CompactFailed    = "failed"
)

func (s *ChatSnapshot) applyCompaction(compaction *ChatCompaction) {
	if compaction == nil {
		return
	}
	if compaction.Status == CompactStarted {
		s.Compacting, s.Running, s.State = true, true, ChatStateCompacting
		return
	}
	if s.Compacting && compaction.Trigger == CompactManual {
		s.Compacting, s.Running = false, false
		if s.State == ChatStateCompacting {
			s.State = ChatStateIdle
		}
	}
	entry := *compaction
	s.Entries = append(s.Entries, ChatEntry{Kind: ChatEntryCompaction, Turn: s.Turn, Compaction: &entry})
}
