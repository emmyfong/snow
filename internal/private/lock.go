package private

import "errors"

// ErrLocked reports that another process holds the file lock.
var ErrLocked = errors.New("file is locked")
