//go:build !windows

package skills

import (
	"errors"
	"syscall"
)

func isCrossVolume(err error) bool { return errors.Is(err, syscall.EXDEV) }
func crossVolumeError() error      { return syscall.EXDEV }
