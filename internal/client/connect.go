package client

import (
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/emmyfong/snow/internal/transport"
)

// ErrServerDidNotStart means the server was started but never answered.
var ErrServerDidNotStart = errors.New("client: server did not start")

// startTimeout bounds how long Connect waits for a server it started.
const startTimeout = 3 * time.Second

// StartFunc starts a server in the background, as StartServer does. The
// output it returns gives the last line the server wrote while it started
// and removes what was kept of it. A nil output means nothing was kept.
type StartFunc func() (output func() string, err error)

// Connect dials the server at path. When no server is there, it calls start
// once and retries with growing pauses until the server answers or
// startTimeout passes. When the server does not answer in time, the error
// ends with the last line the server wrote, which usually says why it
// stopped.
func Connect(path string, start StartFunc) (net.Conn, error) {
	c, err := transport.Dial(path)
	if err == nil {
		return c, nil
	}
	if !errors.Is(err, transport.ErrNoServer) {
		return nil, err
	}
	output, err := start()
	if err != nil {
		return nil, fmt.Errorf("start server: %w", err)
	}
	if output == nil {
		output = func() string { return "" }
	}
	pause := 20 * time.Millisecond
	deadline := time.Now().Add(startTimeout)
	for time.Now().Before(deadline) {
		time.Sleep(pause)
		if c, err = transport.Dial(path); err == nil {
			// The server runs, so its start output is no longer needed.
			output()
			return c, nil
		}
		pause = min(pause*2, 200*time.Millisecond)
	}
	if line := output(); line != "" {
		return nil, fmt.Errorf("%w within %v: %s", ErrServerDidNotStart, startTimeout, line)
	}
	return nil, fmt.Errorf("%w within %v: %w", ErrServerDidNotStart, startTimeout, err)
}
