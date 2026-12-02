package server

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/emmyfong/snow/internal/clauderuntime"
	"github.com/emmyfong/snow/internal/skills"
)

type projectSkillPlugin struct {
	dir     string
	catalog []clauderuntime.Skill
}

func projectSkillsAllowed(projects []string, folder, distro string) bool {
	if distro != "" || !filepath.IsAbs(folder) || len(projects) == 0 {
		return false
	}
	here, err := os.Stat(folder)
	if err != nil || !here.IsDir() {
		return false
	}
	for _, project := range projects {
		if !filepath.IsAbs(project) {
			continue
		}
		if selected, err := os.Stat(project); err == nil && os.SameFile(selected, here) {
			return true
		}
	}
	return false
}

func stageProjectSkills(projects []string, folder, distro string) (plugin projectSkillPlugin, err error) {
	if !projectSkillsAllowed(projects, folder, distro) {
		return plugin, nil
	}
	src := skills.ProjectDir(folder)
	if err := skills.CheckFolders(src); err != nil {
		return plugin, err
	}
	catalog, err := clauderuntime.Skills("", src)
	if err != nil || len(catalog) == 0 {
		return plugin, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, plugin.remove())
			plugin = projectSkillPlugin{}
		}
	}()
	if err = plugin.create(); err != nil {
		return plugin, err
	}
	for _, skill := range catalog {
		if err = plugin.add(src, skill.Name); err != nil {
			return plugin, fmt.Errorf("stage project skill %q: %w", skill.Name, err)
		}
	}

	return plugin, nil
}

func (p *projectSkillPlugin) add(src, name string) error {
	dst := filepath.Join(p.dir, "skills")
	if err := skills.Copy(filepath.Join(src, name), dst, name); err != nil {
		return err
	}
	skill, err := clauderuntime.RestrictProjectSkill(filepath.Join(dst, name))
	if err != nil {
		return err
	}
	p.catalog = append(p.catalog, skill)
	return nil
}

func (p *projectSkillPlugin) create() error {
	dir, err := os.MkdirTemp("", "snow-project-skills-")
	if err != nil {
		return err
	}
	p.dir = dir
	manifest := filepath.Join(dir, ".claude-plugin")
	if err := os.Mkdir(manifest, 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(manifest, "plugin.json"),
		[]byte(`{"name":"`+clauderuntime.ProjectSkillNamespace+`"}`), 0o600)
}

func (p projectSkillPlugin) remove() error {
	if p.dir == "" {
		return nil
	}
	return os.RemoveAll(p.dir)
}
