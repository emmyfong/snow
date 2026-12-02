package api

import (
	"strings"
	"testing"
)

func TestSkillsStateJSON(t *testing.T) {
	st := &SkillsState{Global: "/global", Project: "/project", Connection: "/connection", Rows: []SkillRow{{Name: "demo", Copy: "same as global", State: "installed"}}}
	msg, err := NewSidePaneState(1, 2, st)
	if err != nil {
		t.Fatal(err)
	}
	var got SkillsState
	if err := DecodeSideState(msg, &got); err != nil {
		t.Fatal(err)
	}
	if got.Rows[0] != st.Rows[0] || got.Connection != st.Connection {
		t.Fatalf("round trip: %+v", got)
	}
}

func TestSkillsStateBoundsEncodedReview(t *testing.T) {
	st := &SkillsState{Review: []SkillFileDiff{{Path: "SKILL.md", Kind: "changed", After: strings.Repeat("\x01", MaxFrameSize/3)}}}
	if err := st.Validate(); err == nil {
		t.Fatal("escaped review exceeded the wire limit")
	}
	st = &SkillsState{Rows: []SkillRow{{Name: strings.Repeat("x", MaxFrameSize)}}}
	if err := st.Validate(); err == nil {
		t.Fatal("oversized list exceeded the wire limit")
	}
}
