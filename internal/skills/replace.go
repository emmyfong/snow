package skills

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// rename is replaceable in failure tests. Production moves never overwrite.
var rename = renameNew

// Replace stages the global files, keeps the old copy in backupRoot, then
// installs the staged files. Failed installs restore the old name.
func Replace(copyDir, globalDir, backupRoot string, now time.Time) (backup string, err error) {
	expected, err := Fingerprint(copyDir, globalDir)
	if err != nil {
		return "", err
	}
	return ReplaceReviewed(copyDir, globalDir, backupRoot, now, expected)
}

// ReplaceReviewed replaces only the exact files the user reviewed. Changes to
// either folder before installation preserve the original and require review.
func ReplaceReviewed(copyDir, globalDir, backupRoot string, now time.Time, expected [32]byte) (backup string, err error) {
	if err = ValidName(filepath.Base(copyDir)); err != nil {
		return "", err
	}
	before, err := Fingerprint(copyDir, globalDir)
	if err != nil {
		return "", err
	}
	if before != expected {
		return "", errors.New("skill files changed since review; review again")
	}
	stage, err := os.MkdirTemp(filepath.Dir(copyDir), "."+filepath.Base(copyDir)+".replace-")
	if err != nil {
		return "", fmt.Errorf("stage replacement: %w", err)
	}
	defer func() { err = errors.Join(err, removeTree(stage)) }()
	if err = copyTree(globalDir, stage); err != nil {
		return "", fmt.Errorf("stage global skill: %w", err)
	}
	after, err := Fingerprint(copyDir, globalDir)
	if err != nil {
		return "", err
	}
	if before != expected || after != expected {
		return "", errors.New("skill files changed while preparing replacement; review again")
	}
	if err = checkFolderLinks(backupRoot); err != nil {
		return "", err
	}
	if err = os.MkdirAll(backupRoot, 0o700); err != nil {
		return "", fmt.Errorf("create backup root: %w", err)
	}
	backup, err = os.MkdirTemp(backupRoot, filepath.Base(copyDir)+"-"+now.UTC().Format("20060102T150405.000000000Z")+"-")
	if err != nil {
		return "", fmt.Errorf("reserve backup: %w", err)
	}
	if err = os.Remove(backup); err != nil {
		return "", fmt.Errorf("prepare backup: %w", err)
	}
	retired := ""
	if err = rename(copyDir, backup); err != nil {
		if !isCrossVolume(err) {
			return "", fmt.Errorf("back up skill: %w", err)
		}
		if err = copyTree(copyDir, backup); err != nil {
			return "", errors.Join(fmt.Errorf("copy backup: %w", err), removeTree(backup))
		}
		// Keep the original intact until a sibling rename retires it atomically.
		// RemoveAll(original) could partially delete it before reporting failure.
		retired, err = os.MkdirTemp(filepath.Dir(copyDir), "."+filepath.Base(copyDir)+".old-")
		if err == nil {
			err = os.Remove(retired)
		}
		if err == nil {
			err = rename(copyDir, retired)
		}
		if err != nil {
			return "", errors.Join(fmt.Errorf("retire original: %w", err), removeTree(backup), removeTree(retired))
		}
	}
	restore := backup
	if retired != "" {
		restore = retired
	}
	checked, checkErr := Fingerprint(restore, stage)
	if checkErr != nil || checked != expected {
		changed := errors.New("skill files changed before installation; review again")
		if checkErr != nil {
			changed = checkErr
		}
		if restoreErr := rename(restore, copyDir); restoreErr != nil {
			return backup, errors.Join(changed, fmt.Errorf("restore original from %s: %w", restore, restoreErr))
		}
		if retired != "" {
			changed = errors.Join(changed, removeTree(backup))
		}
		return "", changed
	}
	if err = rename(stage, copyDir); err != nil {
		installErr := fmt.Errorf("install replacement: %w", err)
		if restoreErr := rename(restore, copyDir); restoreErr != nil {
			return backup, errors.Join(installErr, fmt.Errorf("restore original from %s: %w", restore, restoreErr))
		}
		if retired != "" {
			return "", errors.Join(installErr, removeTree(backup))
		}
		return "", installErr
	}
	if retired != "" {
		if err = removeTree(retired); err != nil {
			return backup, fmt.Errorf("replacement installed; old files remain at %s: %w", retired, err)
		}
	}
	return backup, nil
}
func removeTree(dir string) error {
	if dir == "" {
		return nil
	}
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("remove %s: %w", dir, err)
	}
	return nil
}
