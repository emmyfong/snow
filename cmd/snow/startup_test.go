package main

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/emmyfong/snow/internal/transport"
)

func TestInvalidSessionNameShowsRule(t *testing.T) {
	isolateStartup(t)
	for _, tt := range []struct{ name, reason string }{
		{" lead1", "the name starts or ends with a space"},
		{"tab\there", "the name has a control character"},
	} {
		var out, stderr bytes.Buffer
		code := run([]string{tt.name}, &out, &stderr)
		if text := stderr.String(); code != 2 || !strings.Contains(text, "cannot use session name") || !strings.Contains(text, tt.reason) || strings.Contains(text, "api:") {
			t.Errorf("snow %q returned %d, stderr %q", tt.name, code, text)
		}
	}
}

func TestStartupNeedsTerminalBeforeConnecting(t *testing.T) {
	isolateStartup(t)
	path, err := transport.DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	listener, err := transport.Listen(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := listener.Close(); err != nil {
			t.Error(err)
		}
	})
	// A connection proves the CLI attempts to attach. Close it so the
	// regression cannot start a server or leave a session on a test failure.
	accepted := make(chan error, 2)
	go func() {
		for range 2 {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			accepted <- conn.Close()
		}
	}()
	input, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	old := stdin
	stdin = input
	t.Cleanup(func() {
		stdin = old
		if err := input.Close(); err != nil {
			t.Error(err)
		}
	})
	for _, args := range [][]string{nil, {"fresh1"}} {
		var out, stderr bytes.Buffer
		code := run(args, &out, &stderr)
		if text := stderr.String(); code != 1 || !strings.Contains(text, "Snow needs a terminal") {
			t.Errorf("snow %q returned %d, stderr %q", args, code, text)
		}
	}
	select {
	case err := <-accepted:
		t.Errorf("Snow connected to the server without a terminal; fixture close: %v", err)
	default:
	}
}

func isolateStartup(t *testing.T) {
	t.Helper()
	dir, err := os.MkdirTemp("", "snow")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})
	for _, name := range []string{"XDG_RUNTIME_DIR", "LOCALAPPDATA", "HOME", "USERPROFILE"} {
		t.Setenv(name, dir)
	}
	t.Setenv(transport.EnvName, "")
}
