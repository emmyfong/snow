//go:build !linux && !darwin && !windows

package skills

import "errors"

func renameNew(_, _ string) error {
	return errors.New("atomic skill installation is unavailable on this platform")
}
