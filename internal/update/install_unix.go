//go:build !windows

package update

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/emmyfong/snow/internal/private"
)

const (
	binaryName = "snow"
	archiveExt = ".tar.gz"
)

func managedInstall(path string) string {
	switch {
	case strings.Contains(path, "/Caskroom/") || strings.Contains(path, "/Cellar/"):
		return "Use brew upgrade --cask snow."
	case strings.HasPrefix(path, "/usr/bin/") || strings.HasPrefix(path, "/bin/"):
		return "Update Snow with your system package manager."
	case strings.HasPrefix(path, "/nix/store/") || strings.HasPrefix(path, "/snap/"):
		return "Update Snow with the package manager you installed it with."
	}
	return ""
}

func replace(staged, target string) error {
	if err := private.Rename(staged, target); err != nil {
		return fmt.Errorf("replace Snow: %w", err)
	}
	if err := private.SyncDir(filepath.Dir(target)); err != nil {
		return fmt.Errorf("flush the updated executable's folder: %w", err)
	}
	return nil
}
