// Package skills lists the skills in Snow's global folder and a project's
// folder. It reads only. A copy and an update are separate files.
package skills

import (
	"fmt"
	"os"
	"path/filepath"
)

// GlobalDir returns ~/.snow/skills on every OS.
func GlobalDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find home folder: %w", err)
	}
	return filepath.Join(home, ".snow", "skills"), nil
}

// ProjectDir returns the project's skills folder, .claude/skills under
// folder.
func ProjectDir(folder string) string {
	return filepath.Join(folder, ".claude", "skills")
}
