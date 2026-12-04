// Command snow is a terminal multiplexer: sessions that keep running after
// you close the window, on Windows and Linux.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"golang.org/x/term"

	"github.com/emmyfong/snow/internal/client"
	clientcmd "github.com/emmyfong/snow/internal/client/command"
	"github.com/emmyfong/snow/internal/client/keys"
	"github.com/emmyfong/snow/internal/config"
	"github.com/emmyfong/snow/internal/notify"
	"github.com/emmyfong/snow/internal/server"
	"github.com/emmyfong/snow/internal/signin"
	"github.com/emmyfong/snow/internal/store"
	"github.com/emmyfong/snow/internal/transport"
	"github.com/emmyfong/snow/internal/update"
	"github.com/emmyfong/snow/pkg/api"
)

// version is set at release time with -ldflags "-X main.version=...".
var version = "dev"

const usage = `usage:
  snow           open the home page: your sessions, running and saved
  snow <name>    attach to session <name>, or create it
  snow auth      save or remove provider API keys (snow auth help)
  snow claude    configure Snow's hooks and MCP server in Claude Code (snow claude help)
  snow hook      tell Snow what Claude Code does; Claude Code's hooks run it
  snow mcp       offer Snow's panes to Claude Code; Claude Code starts it
  snow version   print the version (also -v, --version)
  snow update    install the latest stable Snow release
  snow help      show this help (also -h, --help)

The names version, update, help, server, auth, claude, hook, and mcp are commands,
not sessions.
Inside a session, press Ctrl+b then d to go back to the home page, and
Ctrl+b alone, then wait, to see every key.
`

// stdin answers questions asked before the screen starts, such as whether
// to restart an older server. Tests replace it.
var stdin io.Reader = os.Stdin

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	cmd, err := parseArgs(args)
	if err != nil {
		help := usage
		switch cmd.kind {
		case kindAuthHelp:
			help = authUsage
		case kindClaudeHelp:
			help = claudeUsage
		}
		_, _ = fmt.Fprintf(stderr, "snow: %v\n%s", err, help)
		return 2
	}
	switch cmd.kind {
	case kindVersion:
		_, _ = fmt.Fprintf(stdout, "snow %s\n", version)
		return 0
	case kindUpdate:
		return runUpdate(stdout, stderr)
	case kindHelp:
		_, _ = fmt.Fprint(stdout, usage)
		return 0
	case kindServer:
		return serve(stderr)
	case kindAuthHelp:
		_, _ = fmt.Fprint(stdout, authUsage)
		return 0
	case kindAuth:
		return runAuth(cmd.auth, stdout, stderr)
	case kindHook:
		return runHook(stdin)
	case kindMCP:
		return runMCP(stdout, stderr)
	case kindClaudeHelp:
		_, _ = fmt.Fprint(stdout, claudeUsage)
		return 0
	case kindClaude:
		return runClaude(cmd.claude, stdin, stdout, stderr)
	default:
		if err := nested(); err != nil {
			_, _ = fmt.Fprintln(stderr, "snow:", err)
			return 1
		}
		return attach(cmd.session, stdout, stderr)
	}
}

// nested returns an error if this process runs inside a snow pane, which the
// server marks with SNOW. A second client inside the first would send
// commands to the wrong shell. An empty SNOW counts as unset.
func nested() error {
	v := os.Getenv(transport.EnvName)
	if v == "" {
		return nil
	}
	where := "already inside a snow session"
	if _, pane, ok := transport.ParsePaneEnv(v); ok {
		where = fmt.Sprintf("%s (pane %d)", where, pane)
	}
	return fmt.Errorf("%s. Detach with Ctrl+b d, then run snow again. To start one here anyway, first run: %s",
		where, unsetHint())
}

// loadConfig reads ~/.snow/config.toml. A missing file gives the defaults;
// a bad one is reported with its line and key. Key bindings, provider
// names, and agent profiles are checked too, so their mistakes stop snow
// before any server starts.
func loadConfig(stderr io.Writer) (config.Config, bool) {
	path, err := config.DefaultPath()
	if err == nil {
		var cfg config.Config
		if cfg, err = config.Load(path); err == nil {
			if err = checkKeys(path, cfg); err == nil {
				var ps []signin.Provider
				if ps, err = providers(cfg, path); err == nil {
					if _, _, err = agentProfiles(cfg, path, ps); err == nil {
						return cfg, true
					}
				}
			}
		}
	}
	_, _ = fmt.Fprintln(stderr, "snow:", err)
	return config.Config{}, false
}

// checkKeys builds the key table once, so a binding it rejects stops snow
// with the file and line, before any server starts.
func checkKeys(path string, cfg config.Config) error {
	_, err := keys.New(cfg.Keys)
	var ke *keys.Error
	if !errors.As(err, &ke) {
		return err
	}
	where := []string{"keys", "prefix"}
	if ke.Setting == "keys.bind" {
		where = []string{"keys", "bind", ke.Key}
	}
	return config.Locate(path, where, ke.Err.Error(), ke)
}

func socketPath(stderr io.Writer) (string, bool) {
	path, err := transport.DefaultPath()
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "snow:", err)
		return "", false
	}
	return path, true
}

// serve runs the background server. Its output goes to a log file next to
// the socket, because a detached process has no terminal.
func serve(stderr io.Writer) int {
	path, ok := socketPath(stderr)
	if !ok {
		return 1
	}
	cfg, ok := loadConfig(stderr)
	if !ok {
		return 1
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		_, _ = fmt.Fprintln(stderr, "snow:", err)
		return 1
	}
	log, logFile, err := server.OpenLog(filepath.Dir(path))
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "snow:", err)
		return 1
	}
	defer func() { _ = logFile.Close() }()
	// SIGTERM is what kill and service managers send; stopping cleanly
	// removes the socket and ends the shells.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// Without a home folder sessions still run; they are only not saved.
	// Project layouts name folders, so they follow the same switch.
	var sessions, projects string
	if cfg.Sessions.Save {
		if sessions, err = store.DefaultDir(); err != nil {
			log.Warn("sessions will not be saved", "err", err)
		}
		if projects, err = store.DefaultProjectsDir(); err != nil {
			log.Warn("project layouts will not be saved", "err", err)
		}
	}
	savedLines := cfg.Sessions.Lines
	if savedLines == 0 {
		savedLines = -1 // the config's 0 is "no lines", the server's is "default"
	}
	// Without chat options, terminal panes still work; a chat says why not.
	chat, err := chatOptions(cfg)
	if err != nil {
		log.Warn("chat panes are off", "err", err)
	}
	agents, err := agentOptions(cfg)
	if err != nil {
		log.Warn("agent profiles", "err", err)
	}
	// Without a home folder, roles that set only a permission mode still work.
	roles, rolesDir, err := roleOptions(cfg)
	if err != nil {
		log.Warn("roles with instructions are off", "err", err)
	}
	// A gateway starts in the background, so a slow one never holds the
	// server. Stop ends only the trees Snow started.
	gateways := startGateways(cfg, log)
	if gateways != nil {
		defer gateways.Stop()
		if chat != nil {
			chat.ProviderStatuses = withGatewayStatuses(chat.ProviderStatuses, gateways)
		}
	}
	// The notifier starts one helper per event; a kind the config turns off
	// starts none.
	desktop := notify.New(notify.Options{NeedsYou: cfg.Notify.NeedsYou, TurnEnd: cfg.Notify.TurnEnd, Log: log})
	opts := server.Options{
		Version: version, Log: log, SessionsDir: sessions, ProjectsDir: projects, SavedLines: savedLines,
		Scrollback: cfg.Scrollback.Lines, DefaultProfile: cfg.Profile.Default, Chat: chat,
		Notify: desktop,
	}
	opts.Agents, opts.Secrets, opts.KeyVars = agents.profiles, agents.secrets, agents.keyVars
	opts.Roles, opts.RolesDir = roles, rolesDir
	if err := server.Run(ctx, opts, path); err != nil {
		log.Error("server stopped", "err", err)
		_, _ = fmt.Fprintln(stderr, "snow:", serveFailure(err, path))
		return 1
	}
	return 0
}

// serveFailure is the one line serve prints when the server stops with err.
// A client that starts this server shows the line, so it names the fix: a
// server that holds the socket lock but cannot be reached must be stopped.
func serveFailure(err error, path string) string {
	if errors.Is(err, transport.ErrInUse) {
		return fmt.Sprintf("another Snow server is already running for %s. If snow cannot reach it, stop it with: %s", path, stopHint)
	}
	return err.Error()
}

func attach(name string, stdout, stderr io.Writer) int {
	cfg, ok := loadConfig(stderr)
	if !ok {
		return 1
	}
	if err := (&api.Attach{Session: name}).Validate(); err != nil {
		_, _ = fmt.Fprintf(stderr, "snow: session name %q: %s\n", name, clientcmd.Reason(err))
		return 1
	}
	if file, ok := stdin.(*os.File); !ok || !term.IsTerminal(int(file.Fd())) {
		_, _ = fmt.Fprintln(stderr, "snow: Snow needs a terminal. Run it in a terminal window.")
		return 1
	}
	return connectClient(name, cfg, stdout, stderr)
}

func connectClient(name string, cfg config.Config, stdout, stderr io.Writer) int {
	path, ok := socketPath(stderr)
	if !ok {
		return 1
	}
	// loadConfig has already found the path; an error here cannot happen.
	cfgPath, _ := config.DefaultPath()
	run := func() (client.Result, error) {
		return client.Run(client.Options{
			Version:    version,
			Config:     &cfg,
			ConfigPath: cfgPath,
			Socket:     path,
			Session:    name,
			Home:       name == "", // plain snow opens the home page
			Input:      stdin,
			Output:     stdout,
			CheckUpdate: func(ctx context.Context) string {
				return update.Available(ctx, version)
			},
			Start: func() (func() string, error) {
				exe, err := os.Executable()
				if err != nil {
					return nil, err
				}
				return client.StartServer(exe, "server")
			},
		})
	}
	res, err := run()
	if res.Restart {
		switch rerr := client.RestartServer(path, version); {
		case errors.Is(rerr, client.ErrServerKeptRunning):
			_, _ = fmt.Fprintf(stderr, "snow: the server is older than restarts and kept running. Stop it with:\n  %s\n", stopHint)
			return 1
		case rerr != nil:
			_, _ = fmt.Fprintln(stderr, "snow:", rerr)
			return 1
		}
		res, err = run()
	}
	switch {
	case err != nil:
		_, _ = fmt.Fprintln(stderr, "snow:", err)
		return 1
	case res.Err != nil:
		_, _ = fmt.Fprintln(stderr, "snow:", res.Err)
		return 1
	}
	if line := leaveLine(res); line != "" {
		_, _ = fmt.Fprintln(stdout, line)
	}
	return 0
}
