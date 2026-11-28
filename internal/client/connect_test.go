package client

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/emmyfong/snow/internal/apitest"
	"github.com/emmyfong/snow/internal/transport"
)

// listenLater starts listening at path after delay, like a server that takes
// a moment to come up, and accepts connections until the test ends. It keeps
// no output.
func listenLater(t *testing.T, path string, delay time.Duration) StartFunc {
	return func() (func() string, error) {
		go func() {
			time.Sleep(delay)
			l, err := transport.Listen(path)
			if err != nil {
				t.Error(err)
				return
			}
			t.Cleanup(func() { _ = l.Close() })
			for {
				c, err := l.Accept()
				if err != nil {
					return
				}
				_ = c.Close()
			}
		}()
		return nil, nil
	}
}

// TestConnectStartsServerWhenMissing: Connect starts a server once, and
// once the server answers it calls output, which removes the kept output.
func TestConnectStartsServerWhenMissing(t *testing.T) {
	path := apitest.SocketPath(t)
	started, read := 0, 0
	listen := listenLater(t, path, 300*time.Millisecond)
	start := func() (func() string, error) {
		started++
		_, err := listen()
		return func() string { read++; return "" }, err
	}
	c, err := Connect(path, start)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	_ = c.Close()
	if started != 1 || read != 1 {
		t.Fatalf("start called %d times and output %d times, want 1 and 1", started, read)
	}
}

func TestConnectUsesRunningServer(t *testing.T) {
	path := apitest.SocketPath(t)
	l, err := transport.Listen(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()
	c, err := Connect(path, func() (func() string, error) {
		t.Fatal("started a server while one was running")
		return nil, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = c.Close()
}

// TestConnectGivesUp: a server that never answers and kept no output gives
// ErrServerDidNotStart with the last dial error.
func TestConnectGivesUp(t *testing.T) {
	path := apitest.SocketPath(t)
	start := time.Now()
	_, err := Connect(path, func() (func() string, error) { return nil, nil }) // "starts" but nothing listens
	if !errors.Is(err, ErrServerDidNotStart) || !errors.Is(err, transport.ErrNoServer) {
		t.Fatalf("Connect error = %v, want ErrServerDidNotStart and the dial error", err)
	}
	if d := time.Since(start); d > 6*time.Second {
		t.Fatalf("gave up after %v", d)
	}
}

// TestConnectPathTooLong: a path the OS cannot dial is reported as too
// long, and no server is started for it.
func TestConnectPathTooLong(t *testing.T) {
	path := filepath.Join(os.TempDir(), strings.Repeat("x", 120), "default.sock")
	_, err := Connect(path, func() (func() string, error) {
		t.Fatal("started a server for a path it cannot dial")
		return nil, nil
	})
	if !errors.Is(err, transport.ErrPathTooLong) {
		t.Fatalf("Connect error = %v, want ErrPathTooLong", err)
	}
}

// TestConnectShowsServerOutput: when the server it started never answers,
// the error ends with the last line the server wrote, so the user sees why.
func TestConnectShowsServerOutput(t *testing.T) {
	start := func() (func() string, error) {
		return func() string { return "mkdir /x: permission denied" }, nil
	}
	_, err := Connect(apitest.SocketPath(t), start)
	if !errors.Is(err, ErrServerDidNotStart) {
		t.Fatalf("Connect error = %v, want ErrServerDidNotStart", err)
	}
	if !strings.HasSuffix(err.Error(), ": mkdir /x: permission denied") {
		t.Fatalf("Connect error = %q, want it to end with the server's output", err)
	}
}

func TestConnectReportsStartFailure(t *testing.T) {
	boom := errors.New("boom")
	_, err := Connect(apitest.SocketPath(t), func() (func() string, error) { return nil, boom })
	if !errors.Is(err, boom) {
		t.Fatalf("Connect error = %v, want the start error", err)
	}
}
