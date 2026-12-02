package server

import (
	"fmt"
	"path/filepath"

	"github.com/emmyfong/snow/internal/clauderuntime"
	"github.com/emmyfong/snow/internal/files"
	"github.com/emmyfong/snow/internal/skills"
)

// runtimeSkills runs on the input reader, outside both state-owner goroutines.
func (s *Server) runtimeSkills(facts runtimeFacts, id string) ([]clauderuntime.Skill, error) {
	if err := connectionSkillRoot(s.opts.Chat.Runtime.Root, id); err != nil {
		return nil, err
	}
	connection, err := s.runtimeConnection(facts, id)
	if err != nil {
		return nil, err
	}
	profile, err := clauderuntime.ProfileFor(s.opts.Chat.Runtime.Root, connection)
	if err != nil {
		return nil, err
	}
	if profile.Distro != "" {
		return nil, fmt.Errorf("%w: this WSL connection's skill root cannot be verified from this host", clauderuntime.ErrSkillUnavailable)
	}
	connectionDir := clauderuntime.SkillDir(profile)
	projectDir := skills.ProjectDir(files.OSPath(facts.folder, facts.host.Distro))
	if err := skills.CheckFolders(connectionDir, projectDir); err != nil {
		return nil, err
	}
	return clauderuntime.Skills(connectionDir, projectDir)
}

func connectionSkillRoot(root, id string) error {
	if !filepath.IsAbs(root) {
		return clauderuntime.ErrProfile
	}
	return skills.CheckFolders(root, filepath.Join(root, "connections"), filepath.Join(root, "connections", id))
}
