package skills

import (
	"errors"
	"golang.org/x/sys/windows"
)

func isCrossVolume(err error) bool { return errors.Is(err, windows.ERROR_NOT_SAME_DEVICE) }
func crossVolumeError() error      { return windows.ERROR_NOT_SAME_DEVICE }
