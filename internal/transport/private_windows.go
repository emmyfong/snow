package transport

import (
	"fmt"
	"os"
	"path/filepath"
)

// DefaultPath is %LOCALAPPDATA%\snow\run\default.sock.
func DefaultPath() (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("find local app data folder: %w", err)
	}
	return filepath.Join(cache, "snow", "run", "default.sock"), nil
}

// pathHint says how to get a shorter DefaultPath, for a socket path that is
// too long.
func pathHint() string {
	return "Move the local app data folder to a shorter path, or run Snow as a user with a shorter profile path."
}

// restrictSocket does nothing on Windows: the socket inherits the folder ACL.
func restrictSocket(string) error { return nil }
