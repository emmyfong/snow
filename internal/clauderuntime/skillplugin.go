package clauderuntime

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"

	"go.yaml.in/yaml/v4"
)

// ProjectSkillNamespace is the name of Snow's per-process Claude plugin.
const ProjectSkillNamespace = "snow-project"

// RestrictProjectSkill rewrites the staged header using only metadata that
// cannot register hooks or grant tool permissions. The project file is untouched.
func RestrictProjectSkill(dir string) (Skill, error) {
	name := filepath.Join(dir, "SKILL.md")
	data, err := os.ReadFile(name)
	if err != nil {
		return Skill{}, err
	}
	fields, body, err := skillMetadata(data)
	if err != nil {
		return Skill{}, err
	}
	folder := filepath.Base(dir)
	command := skillCommandName(folder, fields)
	if command == "" {
		return Skill{}, fmt.Errorf("%w: %q has no valid runtime command", ErrSkillName, folder)
	}
	description, _ := fields["description"].(string)
	safe := map[string]any{"name": command}
	for _, field := range []string{"description", "argument-hint"} {
		if value, ok := fields[field].(string); ok {
			safe[field] = value
		}
	}
	for _, field := range []string{"disable-model-invocation", "user-invocable"} {
		if value, ok := fields[field].(bool); ok {
			safe[field] = value
		}
	}
	header, err := yaml.Marshal(safe)
	if err != nil {
		return Skill{}, fmt.Errorf("encode isolated skill metadata: %w", err)
	}
	// Project files may be read-only. Only the temporary copy is made writable.
	if err := os.Chmod(name, 0o600); err != nil {
		return Skill{}, err
	}
	if err := os.WriteFile(name, bytes.Join([][]byte{[]byte("---\n"), header, []byte("---\n"), body}, nil), 0o600); err != nil {
		return Skill{}, err
	}
	return Skill{Name: folder, CommandName: command, Namespace: ProjectSkillNamespace,
		Source: filepath.Dir(dir), Description: description, State: SkillInstalled}, nil
}
