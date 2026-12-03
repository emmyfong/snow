//go:build !windows

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/emmyfong/snow/internal/config"
)

// TestServerStartErrorReachesClient: when the server that snow starts stops
// at once, snow prints the reason the server gave, not only a time-out.
func TestServerStartErrorReachesClient(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write to a read-only folder")
	}
	// Not t.TempDir: on macOS its path makes the socket path longer than
	// the limit.
	dir, err := os.MkdirTemp("", "snow")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	// The server cannot make its socket folder in a read-only folder.
	runtime := filepath.Join(dir, "run")
	if err := os.Mkdir(runtime, 0o500); err != nil {
		t.Fatal(err)
	}
	// Cleanups run last first: the folder is writable again before
	// RemoveAll.
	t.Cleanup(func() { _ = os.Chmod(runtime, 0o700) })
	t.Setenv("XDG_RUNTIME_DIR", runtime)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("TMPDIR", t.TempDir())
	t.Setenv(asSnow, "1")

	var stdout, stderr bytes.Buffer
	if code := connectClient("rtx", config.Defaults(), &stdout, &stderr); code != 1 {
		t.Fatalf("client exit code = %d, want 1; stderr %q", code, stderr.String())
	}
	out := stderr.String()
	for _, want := range []string{"did not start", "permission denied"} {
		if !strings.Contains(out, want) {
			t.Errorf("stderr %q does not contain %q", out, want)
		}
	}
}
