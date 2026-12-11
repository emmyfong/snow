package api

import (
	"encoding/json"
	"fmt"
)

// PaneSkills lists project and global skills and their reported runtime state.
const PaneSkills = "skills"

// SkillRow is a folder comparison joined with a runtime's reported state.
type SkillRow struct {
	Name   string `json:"name"`
	Copy   string `json:"copy,omitempty"`
	State  string `json:"state,omitempty"`
	Reason string `json:"reason,omitempty"`
	Switch bool   `json:"switch,omitempty"`
	On     bool   `json:"on,omitempty"`
}

// SkillFileDiff is one changed file, before in the project and after globally.
type SkillFileDiff struct {
	Path   string `json:"path"`
	Kind   string `json:"kind"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
}

// MaxSkillReviewBytes bounds text sent in a review; larger reviews remain unavailable.
const MaxSkillReviewBytes = MaxFrameSize - 4096

// SkillsState is the whole skills pane, including unavailable telemetry.
type SkillsState struct {
	Global      string          `json:"global,omitempty"`
	Project     string          `json:"project,omitempty"`
	Connection  string          `json:"connection,omitempty"`
	Scope       string          `json:"scope,omitempty"`
	Applies     string          `json:"applies,omitempty"`
	Rows        []SkillRow      `json:"rows,omitempty"`
	Review      []SkillFileDiff `json:"review,omitempty"`
	ReviewName  string          `json:"review_name,omitempty"`
	NoticeTitle string          `json:"notice_title,omitempty"`
	Notice      string          `json:"notice,omitempty"`
	Loading     bool            `json:"loading,omitempty"`
}

// Kind implements SideState.
func (*SkillsState) Kind() string { return PaneSkills }

// Validate checks the pane state bounds.
func (s *SkillsState) Validate() error {
	if len(s.Rows) > 4096 || len(s.Review) > 4096 {
		return fmt.Errorf("%w: too many skills or changed files", ErrInvalidSidePane)
	}
	size := 0
	for _, d := range s.Review {
		size += len(d.Path) + len(d.Before) + len(d.After)
	}
	if size > MaxSkillReviewBytes {
		return fmt.Errorf("%w: skill review exceeds %d bytes", ErrInvalidSidePane, MaxSkillReviewBytes)
	}
	for _, r := range s.Rows {
		if r.Name == "" {
			return fmt.Errorf("%w: skill has no name", ErrInvalidSidePane)
		}
	}
	encoded, err := json.Marshal(s)
	if err != nil {
		return fmt.Errorf("%w: encode skill state: %w", ErrInvalidSidePane, err)
	}
	if len(encoded) > MaxFrameSize-1024 {
		return fmt.Errorf("%w: skills state exceeds the protocol frame limit", ErrInvalidSidePane)
	}
	return nil
}
