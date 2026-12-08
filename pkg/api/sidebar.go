package api

import "fmt"

// PaneSidebar is the pane that switches between Files and Git.
const PaneSidebar = "sidebar"

// SidebarActView selects the view named by ArgSidebarView.
const SidebarActView = "sidebar-view"

// ArgSidebarView names the Files or Git view to show.
const ArgSidebarView = "view"

// SidebarState carries only the visible view's state.
type SidebarState struct {
	View  string      `json:"view"`
	Files *FilesState `json:"files,omitempty"`
	Git   *GitState   `json:"git,omitempty"`
}

// Kind implements SideState.
func (*SidebarState) Kind() string { return PaneSidebar }

// Validate checks that the payload matches the chosen view.
func (s *SidebarState) Validate() error {
	switch {
	case s.View == PaneFiles && s.Files != nil && s.Git == nil:
		return s.Files.Validate()
	case s.View == PaneGit && s.Git != nil && s.Files == nil:
		return s.Git.Validate()
	default:
		return fmt.Errorf("%w: sidebar state does not match view %q", ErrInvalidSidePane, s.View)
	}
}
