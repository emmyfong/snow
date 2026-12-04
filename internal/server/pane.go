package server

import (
	"os"
	"path"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/emmyfong/snow/internal/shell"
	"github.com/emmyfong/snow/internal/term"
	"github.com/emmyfong/snow/internal/transport"
	"github.com/emmyfong/snow/pkg/api"
)

// pane is one running program, or one chat, in a window.
type pane struct {
	id      int
	profile string
	term    *term.Pane // nil for a chat or side pane
	chat    *chatPane  // nil for a terminal or side pane
	// side is the pane of a registered side kind, sideKind its name, and
	// sideRev its state revision; owned by the model goroutine. sideFrom
	// is the profile of the pane it opened from, which gives its folder's
	// distribution. It is not profile: a side pane is never an agent.
	side     sidePane
	sideKind string
	sideRev  uint64
	sideFrom string
	ended    bool        // its WSL distribution stopped; it waits for r to restart
	dir      string      // the folder it was asked to start in, for a shell that never reports one
	closed   atomic.Bool // Snow closed it; set before its program is ended
	// fetching is set while a goroutine reads the busy pane's frame for the
	// frame loop; owned by the model goroutine.
	fetching bool
	purpose  string // sign-in panes are excluded from agent tools and saved sessions
	// agent is the state snow hook last reported for the agent in this
	// terminal pane, at agentAt; owned by the model goroutine.
	agent   string
	doing   string
	agentAt time.Time
	// commitBefore is HEAD before the agent's tool call that runs git
	// commit, from snow hook, until the hook after the call.
	commitBefore string
	// sawHook is set by the pane's first hook. hookless is set when an
	// agent pane sent none in time: its hooks are not set up.
	sawHook, hookless bool
	// agentWas is the agent state the agent list last showed, and
	// agentSince when the pane entered it; owned by the model goroutine.
	agentWas   string
	agentSince time.Time

	// drivenUntil is when the mark that an agent types into this pane
	// ends; owned by the model goroutine.
	drivenUntil time.Time

	// worktree and branch are the git worktree Snow made for the pane's
	// agent, and its branch; empty for other panes. role is the role the
	// agent started with.
	worktree, branch string
	role             *api.RoleInfo
}

// startPane starts profile's program in dir at cols by rows, below
// preamble, and tells the model goroutine when it exits. An empty profile means the default. The
// launcher decides which folders a profile can use.
func (s *Server) startPane(id, cols, rows int, profile, dir, preamble string) (*pane, error) {
	return s.startPaneArgs(id, cols, rows, profile, dir, preamble, nil)
}

// startPaneArgs is startPane with extra arguments after the profile's
// own, such as a role's Claude Code options.
func (s *Server) startPaneArgs(id, cols, rows int, profile, dir, preamble string, extra []string) (*pane, error) {
	spec, profile, err := s.launch.spec(profile, dir)
	if err != nil {
		return nil, err
	}
	if spec.Args, spec.CmdLine, err = shell.AppendArgs(spec.Args, spec.CmdLine, extra...); err != nil {
		return nil, err
	}
	if s.opts.Socket != "" {
		spec.Env = append(spec.Env, transport.PaneVars(s.opts.Socket, id)...)
	}
	tp, err := term.Start(spec, max(cols, 1), max(rows, 1), term.Options{Scrollback: s.opts.Scrollback, Preamble: preamble})
	if err != nil {
		return nil, err
	}
	p := &pane{id: id, profile: profile, term: tp, dir: dir}
	if s.launch.isAgent(profile) {
		due := func() { s.post(func(st *state) { st.hooksDue(id) }) }
		if s.opts.afterHookWait != nil {
			s.opts.afterHookWait(due)
		} else {
			time.AfterFunc(defaultHookWait, due)
		}
	}
	go func() {
		<-tp.Done()
		// A pane Snow closed did not end with WSL; skip asking.
		ended := !p.closed.Load() && s.wslStopped(profile)
		s.post(func(st *state) { st.paneExited(id, ended) })
	}()
	return p, nil
}

// usableDir returns dir if it is an existing absolute folder, or else the
// user's home folder. The server, not the client, starts the program, and
// it may not see the client's folder.
func usableDir(dir string) string {
	used, _ := usableDirReport(dir)
	return used
}

func usableDirReport(dir string) (string, bool) {
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", false
		}
		return home, false
	}
	if filepath.IsAbs(dir) {
		if fi, err := os.Stat(dir); err == nil && fi.IsDir() {
			return dir, false
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", dir != ""
	}
	return home, true
}

func folderFallbackNotice(dir string) string {
	if dir == "" {
		return ""
	}
	if _, fellBack := usableDirReport(dir); fellBack {
		return "Folder was not found: " + dir + ". The pane started in your home folder."
	}
	return ""
}

func (s *Server) paneFolderNotice(profile, dir string) string {
	if profile == "" && s.launch.shell != nil {
		if sh, ok := s.launch.shell(""); ok {
			profile = sh.Name
		}
	}
	if _, wsl := s.distroOf(profile); wsl && path.IsAbs(dir) {
		return ""
	}
	return folderFallbackNotice(dir)
}

// folder returns the pane's folder: the one its shell last reported, or the
// one it started in.
func (p *pane) folder() string {
	if p.term == nil {
		return p.dir
	}
	if f := p.term.Folder(); f != "" {
		return f
	}
	return p.dir
}

// kind returns the pane's kind: api.PaneTerminal, api.PaneChat, or a side
// kind's name.
func (p *pane) kind() string {
	switch {
	case p.chat != nil:
		return api.PaneChat
	case p.side != nil:
		return p.sideKind
	}
	return api.PaneTerminal
}

// name is what a window that p opens is called.
func (p *pane) name() string {
	if p.term == nil {
		return p.kind()
	}
	return p.profile
}

// close ends p's program, or its chat: the running turn stops and what
// arrived is saved. It waits, so it never runs on the model goroutine.
func (p *pane) close() error {
	switch {
	case p.chat != nil:
		return p.chat.conv.Close()
	case p.side != nil:
		return p.side.Close()
	}
	return p.term.Close()
}
