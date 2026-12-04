package update

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/emmyfong/snow/internal/private"
)

// Install replaces the running executable with the latest stable release.
// It returns the new tag, or current if no later release is available.
func Install(ctx context.Context, current string) (string, error) {
	target, err := executable(current)
	if err != nil {
		return "", err
	}
	return github().install(ctx, current, target)
}

func (r repository) install(ctx context.Context, current, target string) (tag string, err error) {
	if _, ok := parseVersion(current); !ok {
		return "", versionError(current)
	}
	target, err = installTarget(target)
	if err != nil {
		return "", err
	}
	lock, err := openLock(target + ".update.lock")
	if errors.Is(err, private.ErrLocked) {
		return "", fmt.Errorf("another Snow update is running")
	}
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, lock.Close()) }()
	original, err := os.Lstat(target)
	if err != nil {
		return "", fmt.Errorf("inspect installed executable: %w", err)
	}
	tag, err = r.latest(ctx)
	if err != nil {
		return "", err
	}
	if !newer(tag, current) {
		return current, nil
	}
	stage, err := os.MkdirTemp(filepath.Dir(target), ".snow-update-")
	if err != nil {
		return "", fmt.Errorf("stage an update beside %s: %w", target, err)
	}
	defer func() { err = errors.Join(err, os.RemoveAll(stage)) }()
	if err := private.Dir(stage); err != nil {
		return "", fmt.Errorf("protect the update staging folder: %w", err)
	}
	name := "snow_" + runtime.GOOS + "_" + runtime.GOARCH + archiveExt
	if err := r.stage(ctx, tag, name, stage, original.Mode().Perm()); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	info, err := os.Lstat(target)
	if err != nil {
		return "", fmt.Errorf("check the executable before replacing it: %w", err)
	}
	if !os.SameFile(info, original) {
		return "", fmt.Errorf("the Snow executable changed during the update. Run snow update again")
	}
	if err := replace(filepath.Join(stage, binaryName), target); err != nil {
		return "", err
	}
	return tag, nil
}

func openLock(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open update lock: %w", err)
	}
	if err := private.TryLock(f); err != nil {
		return nil, errors.Join(err, f.Close())
	}
	return f, nil
}
