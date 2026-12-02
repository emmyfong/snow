package server

import (
	"path/filepath"

	"github.com/emmyfong/snow/internal/clauderuntime"
	"github.com/emmyfong/snow/internal/skills"
)

func paneClaudeProfile(root, id string) (clauderuntime.Profile, error) {
	if _, err := clauderuntime.NewProfile(root, id, clauderuntime.Subscription); err != nil {
		return clauderuntime.Profile{}, err
	}
	if err := connectionSkillRoot(root, id); err != nil {
		return clauderuntime.Profile{}, err
	}
	conn, err := clauderuntime.LoadConnection(root, id)
	if err != nil {
		return clauderuntime.Profile{}, err
	}
	return clauderuntime.ProfileFor(root, conn)
}

func connectionSkillRoot(root, id string) error {
	if !filepath.IsAbs(root) {
		return clauderuntime.ErrProfile
	}
	return skills.CheckFolders(root, filepath.Join(root, "connections"), filepath.Join(root, "connections", id))
}
