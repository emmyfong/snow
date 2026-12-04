package update

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/emmyfong/snow/internal/private"
	"golang.org/x/sys/windows"
)

const (
	binaryName = "snow.exe"
	archiveExt = ".zip"
)

func managedInstall(path string) string {
	path = strings.ToLower(path)
	switch {
	case strings.Contains(path, `\microsoft\winget\`) || strings.Contains(path, `\windowsapps\`):
		return "Update Snow with winget."
	case strings.Contains(path, `\scoop\apps\`):
		return "Use scoop update snow."
	case strings.Contains(path, `\chocolatey\`):
		return "Use choco upgrade snow."
	}
	for _, key := range []string{"ProgramFiles", "ProgramFiles(x86)"} {
		if root := os.Getenv(key); root != "" && strings.HasPrefix(path, strings.ToLower(filepath.Clean(root))+`\`) {
			return "Update Snow with its original installer."
		}
	}
	return ""
}

func replace(staged, target string) error {
	// A running executable can be moved, but it cannot be overwritten.
	// Keep the backup outside staging so it survives a failed rollback.
	backup := target + ".old-" + filepath.Base(filepath.Dir(staged))
	if err := private.Rename(target, backup); err != nil {
		return fmt.Errorf("move the running Snow executable aside: %w", err)
	}
	if err := private.Rename(staged, target); err != nil {
		if restoreErr := private.Rename(backup, target); restoreErr != nil {
			err = errors.Join(err, fmt.Errorf("restore the previous executable from %s: %w", backup, restoreErr))
		}
		return fmt.Errorf("replace Snow: %w", err)
	}
	// The running process retains its backup. A later update can collect it
	// once Windows lets the file be unlinked.
	dir := filepath.Dir(target)
	leftovers, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("find old executables after updating Snow: %w", err)
	}
	for _, old := range leftovers {
		if !old.Type().IsRegular() || !strings.HasPrefix(old.Name(), filepath.Base(target)+".old-.snow-update-") {
			continue
		}
		if err := os.Remove(filepath.Join(dir, old.Name())); err != nil && !errors.Is(err, fs.ErrNotExist) &&
			!errors.Is(err, windows.ERROR_ACCESS_DENIED) && !errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
			return fmt.Errorf("remove the old executable after updating Snow: %w", err)
		}
	}
	return nil
}
