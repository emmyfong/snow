package client

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"unicode/utf8"

	"github.com/emmyfong/snow/internal/client/ui"
)

// startOutputMax bounds how much of the server's start output is read. The
// client shows only the last line.
const startOutputMax = 2 << 10

// startLineMax bounds the line shown, in characters, so a long line cannot
// fill the error.
const startLineMax = 200

// StartServer launches exe with args as a detached background process: it
// keeps running after this process and its terminal window close. The
// server's standard output and error go to a private temporary file, so a
// server that stops before it opens its log can still say why. output
// returns the last line in that file and removes the file; it is never nil.
func StartServer(exe string, args ...string) (output func() string, err error) {
	cmd := exec.Command(exe, args...)
	cmd.SysProcAttr = detached()
	// The server outlives this terminal. Starting it in the home folder
	// keeps it from holding the client's folder open (Windows cannot
	// delete a folder in use); sessions get their folder from Attach.
	if home, err := os.UserHomeDir(); err == nil {
		cmd.Dir = home
	}
	// Not a pipe: a server that writes to its standard error after this
	// client exits would end with SIGPIPE. Without the file the server
	// starts as before, with its output discarded.
	output = func() string { return "" }
	f, ferr := os.CreateTemp("", "snow-start-*.txt")
	if ferr == nil {
		cmd.Stdout, cmd.Stderr = f, f
		output = startOutput(f.Name())
	}
	err = cmd.Start()
	if ferr == nil {
		// The child has its own copy of the file once it starts. Close
		// this one first: Windows cannot remove a file that is open.
		_ = f.Close()
	}
	if err != nil {
		output()
		return nil, fmt.Errorf("launch %s: %w", exe, err)
	}
	// The server outlives this process; nobody waits for it.
	if err := cmd.Process.Release(); err != nil {
		output()
		return nil, fmt.Errorf("release server process: %w", err)
	}
	return output, nil
}

// startOutput returns a function that reads the last line of the file at
// name and then removes the file.
func startOutput(name string) func() string {
	return func() string {
		line := lastLine(name)
		// On Windows a running server holds the file open, so it cannot be
		// removed. It stays in the temporary folder; it is small.
		_ = os.Remove(name)
		return line
	}
}

// lastLine returns the last non-empty line in the final startOutputMax
// bytes of the file at name, or "" when there is none, cut to startLineMax
// characters. The text comes from another process, so escape sequences and
// control characters are dropped. The "snow: " that the server puts before
// its errors is dropped too.
func lastLine(name string) string {
	f, err := os.Open(name)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return ""
	}
	offset := max(info.Size()-startOutputMax, 0)
	buf := make([]byte, info.Size()-offset)
	n, err := f.ReadAt(buf, offset)
	if err != nil && !errors.Is(err, io.EOF) {
		return ""
	}
	buf = buf[:n]
	// A read that starts inside a character must not show its tail as an
	// invalid character.
	for offset > 0 && len(buf) > 0 && !utf8.RuneStart(buf[0]) {
		buf = buf[1:]
	}
	lines := strings.Split(string(buf), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if line := strings.TrimSpace(ui.PlainLine(lines[i])); line != "" {
			line = strings.TrimPrefix(line, "snow: ")
			if runes := []rune(line); len(runes) > startLineMax {
				line = string(runes[:startLineMax]) + "…"
			}
			return line
		}
	}
	return ""
}
