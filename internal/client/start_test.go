package client

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestServerOutputLastLine: the start output gives the last line the server
// wrote, safe to print, and removes the file.
func TestServerOutputLastLine(t *testing.T) {
	tests := []struct {
		name, output, want string
	}{
		{"error line", "snow: mkdir /x: permission denied\n", "mkdir /x: permission denied"},
		{"last of many", "first\nsecond\n", "second"},
		{"blank lines after", "the reason\n\n  \n", "the reason"},
		{"windows line ends", "first\r\nthe reason\r\n", "the reason"},
		{"escape codes", "\x1b[31mred\x1b[0m \x07text\n", "red text"},
		{"prefix only at the start", "listen: snow: busy\n", "listen: snow: busy"},
		{"longer than the limit", strings.Repeat("x", 3*startOutputMax) + "\nthe reason\n", "the reason"},
		{"one long line", strings.Repeat("a", startOutputMax) + strings.Repeat("b", startOutputMax), strings.Repeat("b", 200) + "…"},
		{"at the length limit", strings.Repeat("c", 200) + "\n", strings.Repeat("c", 200)},
		// The read starts inside a "€"; the rest of that character is dropped.
		{"split character at the start", strings.Repeat("€", startOutputMax), strings.Repeat("€", 200) + "…"},
		{"empty", "", ""},
		{"blank", "\n \n", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			name := filepath.Join(t.TempDir(), "start.txt")
			if err := os.WriteFile(name, []byte(tt.output), 0o600); err != nil {
				t.Fatal(err)
			}
			if got := startOutput(name)(); got != tt.want {
				t.Errorf("output = %q, want %q", got, tt.want)
			}
			if _, err := os.Stat(name); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("the file is still there: %v", err)
			}
		})
	}
	t.Run("missing file", func(t *testing.T) {
		if got := startOutput(filepath.Join(t.TempDir(), "none.txt"))(); got != "" {
			t.Errorf("output = %q, want none", got)
		}
	})
}

// startHelper makes the test binary act as a server that fails to start:
// TestStartServerHelper writes to both outputs, then to the marker file
// named by the variable, and exits.
const startHelper = "SNOW_TEST_START_HELPER"

// TestStartServerKeepsOutput: a server started by StartServer writes to its
// standard output and error, and output gives its last line.
func TestStartServerKeepsOutput(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "done")
	t.Setenv(startHelper, marker)
	// Keep the start file and the child's folder out of the real ones.
	tmp := t.TempDir()
	for _, name := range []string{"TMPDIR", "TMP", "TEMP", "HOME", "USERPROFILE"} {
		t.Setenv(name, tmp)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	output, err := StartServer(exe, "-test.run=^TestStartServerHelper$")
	if err != nil {
		t.Fatalf("StartServer: %v", err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(marker); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the helper never finished")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if got, want := output(), "listen: the reason"; got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
}

// TestStartServerHelper is the server that TestStartServerKeepsOutput
// starts. It does nothing in a normal test run.
func TestStartServerHelper(t *testing.T) {
	marker := os.Getenv(startHelper)
	if marker == "" {
		t.Skip("runs only as the child of TestStartServerKeepsOutput")
	}
	_, _ = fmt.Fprintln(os.Stdout, "to standard output")
	_, _ = fmt.Fprintln(os.Stderr, "snow: listen: the reason")
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		os.Exit(2)
	}
	// Exit before the test framework prints its result to standard output.
	os.Exit(1)
}
