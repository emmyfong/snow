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

// Replacement identifies the files retained by an explicit replacement.
type Replacement struct {
	// Backup is the central archive of the project copy before replacement.
	Backup string
	// Recovery is the original tree on its volume when the archive required a copy.
	// It retains writes made through handles opened before replacement.
	Recovery string
}

// Replace stages the global files, keeps the old copy in backupRoot, then
// installs the staged files. Failed installs restore the old name. A cross-volume
// archive also retains the original tree as a recovery path on its own volume.
func Replace(copyDir, globalDir, backupRoot string, now time.Time) (result Replacement, err error) {
	expected, err := Fingerprint(copyDir, globalDir)
	if err != nil {
		return Replacement{}, err
	}
	return ReplaceReviewed(copyDir, globalDir, backupRoot, now, expected)
}

// ReplaceReviewed replaces only the exact files the user reviewed. Changes to
// either folder before installation preserve the original and require review.
func ReplaceReviewed(copyDir, globalDir, backupRoot string, now time.Time, expected [32]byte) (result Replacement, err error) {
	if err = ValidName(filepath.Base(copyDir)); err != nil {
		return Replacement{}, err
	}
	before, err := Fingerprint(copyDir, globalDir)
	if err != nil {
		return Replacement{}, err
	}
	if before != expected {
		return Replacement{}, errors.New("skill files changed since review; review again")
	}
	stage, err := os.MkdirTemp(filepath.Dir(copyDir), "."+filepath.Base(copyDir)+".replace-")
	if err != nil {
		return Replacement{}, fmt.Errorf("stage replacement: %w", err)
	}
	defer func() { err = errors.Join(err, removeTree(stage)) }()
	if err = copyTree(globalDir, stage); err != nil {
		return Replacement{}, fmt.Errorf("stage global skill: %w", err)
	}
	after, err := Fingerprint(copyDir, globalDir)
	if err != nil {
		return Replacement{}, err
	}
	if before != expected || after != expected {
		return Replacement{}, errors.New("skill files changed while preparing replacement; review again")
	}
	if err = checkFolderLinks(backupRoot); err != nil {
		return Replacement{}, err
	}
	if err = os.MkdirAll(backupRoot, 0o700); err != nil {
		return Replacement{}, fmt.Errorf("create backup root: %w", err)
	}
	backup, err := os.MkdirTemp(backupRoot, filepath.Base(copyDir)+"-"+now.UTC().Format("20060102T150405.000000000Z")+"-")
	if err != nil {
		return Replacement{}, fmt.Errorf("reserve backup: %w", err)
	}
	if err = os.Remove(backup); err != nil {
		return Replacement{}, fmt.Errorf("prepare backup: %w", err)
	}
	retired := ""
	if err = rename(copyDir, backup); err != nil {
		if !isCrossVolume(err) {
			return Replacement{}, fmt.Errorf("back up skill: %w", err)
		}
		if err = copyTree(copyDir, backup); err != nil {
			return Replacement{}, errors.Join(fmt.Errorf("copy backup: %w", err), removeTree(backup))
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
			return Replacement{}, errors.Join(fmt.Errorf("retire original: %w", err), removeTree(backup), removeTree(retired))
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
			return Replacement{Backup: backup, Recovery: retired}, errors.Join(changed, fmt.Errorf("restore original from %s: %w", restore, restoreErr))
		}
		if retired != "" {
			changed = errors.Join(changed, removeTree(backup))
		}
		return Replacement{}, changed
	}
	if err = rename(stage, copyDir); err != nil {
		installErr := fmt.Errorf("install replacement: %w", err)
		if restoreErr := rename(restore, copyDir); restoreErr != nil {
			return Replacement{Backup: backup, Recovery: retired}, errors.Join(installErr, fmt.Errorf("restore original from %s: %w", restore, restoreErr))
		}
		if retired != "" {
			return Replacement{}, errors.Join(installErr, removeTree(backup))
		}
		return Replacement{}, installErr
	}
	// A copied archive cannot retain later writes to open original files.
	// Keep the retired tree on its volume so those writes remain recoverable.
	return Replacement{Backup: backup, Recovery: retired}, nil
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
