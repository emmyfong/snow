//go:build !windows

package term

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestPTYMasterNotInherited(t *testing.T) {
	if _, err := os.Stat("/proc/self/fd"); errors.Is(err, os.ErrNotExist) {
		t.Skip("requires /proc/self/fd")
	} else if err != nil {
		t.Fatal(err)
	}
	startReal(t, Spec{Path: "/bin/sh"})
	p, err := startPTY(Spec{Path: "ls", Args: []string{"-l", "/proc/self/fd"}}, 200, 24)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	output, err := io.ReadAll(p)
	// Linux reports EIO when the last slave descriptor closes.
	if err != nil && !errors.Is(err, syscall.EIO) {
		t.Fatal(err)
	}
	if err := p.Wait(context.Background()); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(output), "ptmx") {
		t.Fatalf("child inherited a PTY master:\n%s", output)
	}
}

func TestStartErrorNamesPathOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "noexecsh")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := startPTY(Spec{Path: path}, 80, 24)
	if err == nil {
		t.Fatal("startPTY succeeded for a file without execute permission")
	}
	if got := strings.Count(err.Error(), path); got != 1 || !strings.HasSuffix(err.Error(), "permission denied") || !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("start error %q names the path %d times or misses the reason", err, got)
	}
}

func TestUnixShellEcho(t *testing.T) {
	p := startReal(t, Spec{Path: "/bin/sh"})
	waitForPrompt(t, p, "$ ")
	typeLine(p, "echo snowterm")
	waitForCount(t, p, "snowterm", 2)
}

func TestUnixResize(t *testing.T) {
	p := startReal(t, Spec{Path: "/bin/sh"})
	waitForPrompt(t, p, "$ ")
	if err := p.Resize(120, 40); err != nil {
		t.Fatal(err)
	}
	typeLine(p, "stty size")
	waitForCount(t, p, "40 120", 1)
}

func TestUnixExitDetected(t *testing.T) {
	p := startReal(t, Spec{Path: "/bin/sh"})
	waitForPrompt(t, p, "$ ")
	typeLine(p, "exit")
	waitDone(t, p, "exit")
}

func TestUnixCloseEndsLongRunningProgram(t *testing.T) {
	p := startReal(t, Spec{Path: "/bin/sh", Args: []string{"-c", "sleep 600"}})
	start := time.Now()
	if err := p.Close(); err != nil {
		t.Logf("close: %v", err)
	}
	waitDone(t, p, "close")
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("close took %v", d)
	}
}

func TestUnixDirAndTerm(t *testing.T) {
	// macOS links /tmp to /private/tmp, and pwd prints the resolved path.
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p := startReal(t, Spec{Path: "/bin/sh", Dir: dir})
	waitForPrompt(t, p, "$ ")
	widen(t, p) // macOS temp paths are long
	typeLine(p, `echo "dir=$(pwd) term=$TERM"`)
	waitForCount(t, p, "dir="+dir+" term=xterm-256color", 1)
}

func TestUnixControllingTerminal(t *testing.T) {
	p := startReal(t, Spec{Path: "/bin/sh"})
	waitForPrompt(t, p, "$ ")
	if strings.Contains(p.Text(), "job control turned off") {
		t.Fatalf("shell has no controlling terminal:\n%s", p.Text())
	}
}

// TestUnixExitStatus: a program's exit status is kept, and a non-zero one is
// an ExitError, not a failure of the pane.
func TestUnixExitStatus(t *testing.T) {
	p := startReal(t, Spec{Path: "/bin/sh", Args: []string{"-c", "exit 3"}})
	waitDone(t, p, "exit 3")
	code, ok := p.ExitStatus()
	if !ok || code != 3 {
		t.Fatalf("ExitStatus = %d, %v; want 3, true", code, ok)
	}
	var exit *ExitError
	if !errors.As(p.Err(), &exit) || exit.Code != 3 {
		t.Fatalf("Err = %v, want an ExitError with code 3", p.Err())
	}

	ok0 := startReal(t, Spec{Path: "/bin/sh", Args: []string{"-c", "exit 0"}})
	waitDone(t, ok0, "exit 0")
	if code, ok := ok0.ExitStatus(); !ok || code != 0 {
		t.Fatalf("successful ExitStatus = %d, %v; want 0, true", code, ok)
	}
}
