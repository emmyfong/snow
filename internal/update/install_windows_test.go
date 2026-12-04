package update

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestUpdateReplacesRunningWindowsExecutable(t *testing.T) {
	const childEnv = "SNOW_UPDATE_WINDOWS_TEST_CHILD"
	if os.Getenv(childEnv) == "1" {
		fmt.Println("ready")
		if bufio.NewScanner(os.Stdin).Scan() {
			fmt.Println("alive")
		}
		os.Exit(0)
	}

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), binaryName)
	if err := os.WriteFile(target, data, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	process := exec.CommandContext(ctx, target, "-test.run=^TestUpdateReplacesRunningWindowsExecutable$")
	process.Env = append(os.Environ(), childEnv+"=1")
	in, err := process.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := process.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := process.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = process.Process.Kill()
		_ = process.Wait()
	})
	lines := bufio.NewScanner(out)
	if !lines.Scan() || lines.Text() != "ready" {
		t.Fatalf("old process did not start: %q (%v)", lines.Text(), lines.Err())
	}

	dir, err := os.MkdirTemp(filepath.Dir(target), ".snow-update-")
	if err != nil {
		t.Fatal(err)
	}
	staged := filepath.Join(dir, binaryName)
	if err := os.WriteFile(staged, []byte("new Snow"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := replace(staged, target); err != nil {
		t.Fatal(err)
	}
	assertBinary(t, target, "new Snow")
	if _, err := fmt.Fprintln(in, "check"); err != nil {
		t.Fatal(err)
	}
	if !lines.Scan() || lines.Text() != "alive" {
		t.Fatalf("old process did not survive: %q (%v)", lines.Text(), lines.Err())
	}
	if err := process.Wait(); err != nil {
		t.Fatal(err)
	}
}

func TestUpdateRestoresOldWindowsExecutableWhenSwapFails(t *testing.T) {
	target := testExecutable(t)
	staged := filepath.Join(filepath.Dir(target), ".snow-update-missing", binaryName)
	if err := replace(staged, target); err == nil {
		t.Fatal("replace unexpectedly succeeded with a missing executable")
	}
	assertBinary(t, target, "old Snow")
}
