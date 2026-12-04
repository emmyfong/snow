package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	tea "charm.land/bubbletea/v2"
	"github.com/emmyfong/snow/internal/client/keys"
	"github.com/emmyfong/snow/internal/client/session"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/internal/config"
	"github.com/emmyfong/snow/pkg/api"
	"golang.org/x/term"
)

// Options configures a client run.
type Options struct {
	Version string
	Socket  string
	Session string         // the session to attach to or create; "" creates a numbered one
	Home    bool           // open the home page instead of attaching to Session
	Dir     string         // the folder a new session starts in; "" means the current one
	Start   StartFunc      // starts a server when none answers
	Config  *config.Config // the user's settings; nil means the defaults
	// ConfigPath is the config file /theme saves to; "" saves nothing.
	ConfigPath string
	Input      io.Reader // nil means standard input
	Output     io.Writer // nil means standard output
	// CheckUpdate returns a newer release for the home page, or an empty string.
	CheckUpdate func(context.Context) string
	// AnyServerBuild attaches to a server of another version on the same
	// protocol. Without it Run asks the user to restart that server.
	AnyServerBuild bool
}

// outboxSize bounds queued messages to the server. Keys from fast typing fit
// many times over.
const outboxSize = 1024

// Run connects to the server, attaches, and shows the session until the user
// detaches or the connection closes.
func Run(opts Options) (Result, error) {
	cfg := config.Defaults()
	if opts.Config != nil {
		cfg = *opts.Config
	}
	if err := (&api.Attach{Session: opts.Session}).Validate(); err != nil {
		return Result{}, fmt.Errorf("session name %q: %w", opts.Session, err)
	}
	th, err := theme.Named(cfg.Theme.Name)
	if err != nil {
		return Result{}, fmt.Errorf("config: theme.name: %w", err)
	}
	table, err := keys.New(cfg.Keys)
	if err != nil {
		return Result{}, fmt.Errorf("config: %w", err)
	}
	raw, err := Connect(opts.Socket, opts.Start)
	if err != nil {
		return Result{}, err
	}
	defer func() { _ = raw.Close() }()
	conn := api.NewConn(raw)

	// terminalSize falls back to 80x24, so the size is always known here.
	cols, rows, _ := acceptedSize(terminalSize(opts.Output))
	hello := api.Hello{ClientVersion: opts.Version, Protocol: api.ProtocolVersion, Cols: cols, Rows: rows}
	w, err := api.ClientHandshake(conn, hello)
	var mismatch *api.VersionMismatchError
	protocolMismatch := false
	if err != nil {
		if !errors.As(err, &mismatch) {
			return Result{}, fmt.Errorf("connect to server: %w", err)
		}
		protocolMismatch = true
	} else if w.ServerVersion != opts.Version && !opts.AnyServerBuild {
		mismatch = &api.VersionMismatchError{
			ClientVersion: opts.Version, ServerVersion: w.ServerVersion,
			ClientProtocol: hello.Protocol, ServerProtocol: w.Protocol,
		}
	}

	// One goroutine writes every message in order. Sending from tea.Cmds
	// would run them concurrently and could reorder fast typing.
	var send func(api.Message)
	var out chan api.Message
	var outDone chan struct{}
	if protocolMismatch {
		send = func(api.Message) {}
	} else {
		out = make(chan api.Message, outboxSize)
		outDone = make(chan struct{})
		go func() {
			defer close(outDone)
			for m := range out {
				if conn.Send(m) != nil {
					break
				}
			}
			// Keep draining after a failed send: a full queue would block
			// send, and with it the screen, until the receiver sees the close.
			for range out {
			}
		}()
		send = func(m api.Message) { out <- m }
		defer func() {
			close(out)
			flushOutbox(outDone, outboxFlushTimeout)
		}()
	}

	dir := opts.Dir
	homeNotice := ""
	if dir == "" {
		if cwd, err := os.Getwd(); err == nil {
			dir = cwd
		} else {
			// The client reports this failure on the home page.
			homeNotice = "Snow could not read the current folder. New sessions start in your home folder."
		}
	}
	a := newHomeApp(send, opts.Version, dir, th, session.WithKeys(table), session.WithChatUsage(cfg.Chat.Usage))
	if opts.CheckUpdate != nil {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		a.checkUpdate = func() tea.Msg { return updateAvailableMsg(opts.CheckUpdate(ctx)) }
	}
	a.Update(w)
	a.setHomeNotice(homeNotice)
	if mismatch != nil {
		a.askRestart(mismatch)
	}
	a.configTheme = th
	a.setKeys(table)
	a.terminalBackground = cfg.Theme.Background == config.BackgroundTerminal
	if opts.ConfigPath != "" {
		a.saveTheme = func(name string) error { return config.SetTheme(opts.ConfigPath, name) }
		a.configPath = opts.ConfigPath
		// The theme in the file now is the one in use; watch for later
		// changes only.
		if fi, err := os.Stat(opts.ConfigPath); err == nil {
			a.configMod = fi.ModTime()
		}
	}
	if !opts.Home && !protocolMismatch {
		a.attachStart(opts.Session)
	}
	a.cols, a.rows = cols, rows
	a.screen.SetSize(cols, rows)

	popts := []tea.ProgramOption{tea.WithWindowSize(cols, rows)}
	if opts.Input != nil {
		popts = append(popts, tea.WithInput(opts.Input))
	}
	if opts.Output != nil {
		popts = append(popts, tea.WithOutput(opts.Output))
	}
	p := tea.NewProgram(a, popts...)
	if !protocolMismatch {
		go receive(conn, p)
	}
	_, runErr := p.Run()
	if runErr != nil {
		runErr = fmt.Errorf("run screen: %w", runErr)
	}
	if err := a.restoreDefaultColors(opts.Output); err != nil {
		runErr = errors.Join(runErr, fmt.Errorf("restore terminal colors: %w", err))
	}
	return a.result, runErr
}

// receive delivers server messages to the program as Bubble Tea messages, so
// no goroutine but the program's touches the model.
func receive(conn *api.Conn, p *tea.Program) {
	for {
		m, err := conn.Receive()
		if errors.Is(err, api.ErrUnknownType) || errors.Is(err, api.ErrBadPayload) {
			continue
		}
		if err != nil {
			p.Send(connClosedMsg{})
			return
		}
		p.Send(m)
	}
}

// terminalSize reads the size of the terminal behind out, or 80x24.
func terminalSize(out io.Writer) (cols, rows int) {
	f, ok := out.(*os.File)
	if out == nil {
		f, ok = os.Stdout, true
	}
	if ok {
		if w, h, err := term.GetSize(int(f.Fd())); err == nil && w > 0 && h > 0 {
			return w, h
		}
	}
	return 80, 24
}
