package update

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func executable(current string) (string, error) {
	if _, ok := parseVersion(current); !ok {
		return "", versionError(current)
	}
	path, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("locate Snow: %w", err)
	}
	return installTarget(path)
}

func versionError(current string) error {
	if current == "dev" || strings.HasPrefix(current, "dev-") {
		return fmt.Errorf("this is a source build. Rebuild from your checkout or run go install github.com/emmyfong/snow/cmd/snow@latest")
	}
	return fmt.Errorf("version %q is outside the stable release channel. Use its original installation method", current)
}

func installTarget(path string) (string, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", fmt.Errorf("resolve the Snow executable: %w", err)
	}
	if command := managedInstall(resolved); command != "" {
		return "", fmt.Errorf("this Snow installation is managed externally. %s", command)
	}
	// Replace the executable itself. A link or a launcher may belong to a
	// package manager even when the executable's version is a release tag.
	if !filepath.IsAbs(path) || !strings.EqualFold(filepath.Base(resolved), binaryName) {
		return "", fmt.Errorf("run snow update with the standalone Snow executable directly")
	}
	info, err := os.Lstat(path)
	if err != nil {
		return "", fmt.Errorf("inspect the Snow executable: %w", err)
	}
	if !info.Mode().IsRegular() || info.Mode()&(fs.ModeSetuid|fs.ModeSetgid) != 0 {
		return "", fmt.Errorf("the Snow executable must be an ordinary file")
	}
	return resolved, nil
}
