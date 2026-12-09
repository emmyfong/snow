package server

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/emmyfong/snow/internal/apitest"
	"github.com/emmyfong/snow/internal/git"
	"github.com/emmyfong/snow/internal/gittest"
	"github.com/emmyfong/snow/internal/term"
	"github.com/emmyfong/snow/internal/worktree"
	"github.com/emmyfong/snow/pkg/api"
)

// openGitPane attaches c to a new session in dir and splits its first pane
// with a git pane. It returns the git pane's ID.
func openGitPane(t *testing.T, c *apitest.Client, dir string) int {
	t.Helper()
	c.Send(&api.Attach{Session: "git", Create: true, Dir: dir})
	first := shownPanes(nextLayout(t, c, func(*api.Layout) bool { return true }))[0].ID
	c.Send(&api.Command{Op: api.OpSplit, Target: first, Args: map[string]string{api.ArgDir: api.DirRight, api.ArgKind: api.PaneGit}})
	l := nextLayout(t, c, func(l *api.Layout) bool { return len(shownPanes(l)) == 2 })
	for _, p := range shownPanes(l) {
		if p.Kind == api.PaneGit {
			return p.ID
		}
	}
	t.Fatal("no git pane")
	return 0
}

// waitGit reads until the git pane's state satisfies ok, and returns it.
func waitGit(t *testing.T, c *apitest.Client, pane int, ok func(*api.GitState) bool) api.GitState {
	t.Helper()
	var st api.GitState
	c.WaitSide(pane, func(s *api.SidePaneState) bool {
		var got api.GitState
		if err := api.DecodeSideState(s, &got); err != nil {
			t.Fatal(err)
		}
		st = got
		return ok(&got)
	})
	return st
}

func writeFile(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestGitPaneStageCommit: the pane lists the folder's changes, shows a
// diff, stages one file, and commits it with the user's identity; the
// other change stays.
func TestGitPaneStageCommit(t *testing.T) {
	repo := t.TempDir() // before the server, so its shell has ended when the folder goes
	gittest.Repo(t, repo)
	writeFile(t, repo, "a.txt", "changed\n")
	writeFile(t, repo, "b.txt", "new\n")
	s := New(testOptions())
	t.Cleanup(s.Close)
	c := connect(t, s, 120, 30)
	pane := openGitPane(t, c, repo)

	st := waitGit(t, c, pane, func(st *api.GitState) bool { return len(st.Changes) == 2 })
	if st.Branch != "main" || st.Folder != repo {
		t.Fatalf("state %+v, want main in %s", st, repo)
	}

	c.Send(&api.SidePaneAction{Pane: pane, Action: api.GitActDiff, Args: map[string]string{api.ArgGitPath: "a.txt"}})
	st = waitGit(t, c, pane, func(st *api.GitState) bool { return st.Diff != nil && !st.Loading })
	if !hasDiffLine(st.Diff, api.GitLineAdd, "changed") || !hasDiffLine(st.Diff, api.GitLineRemove, "a") {
		t.Fatalf("diff %+v", st.Diff)
	}
	c.Send(&api.SidePaneAction{Pane: pane, Action: api.GitActCloseDiff})
	waitGit(t, c, pane, func(st *api.GitState) bool { return st.Diff == nil && !st.Loading })

	c.Send(&api.SidePaneAction{Pane: pane, Action: api.GitActStage, Args: map[string]string{api.ArgGitPath: "b.txt"}})
	waitGit(t, c, pane, func(st *api.GitState) bool {
		return !st.Loading && len(st.Changes) == 2 && st.Changes[1].Path == "b.txt" && st.Changes[1].Staged()
	})

	c.Send(&api.SidePaneAction{Pane: pane, Action: api.GitActCommit, Args: map[string]string{api.ArgGitMessage: "add b"}})
	st = waitGit(t, c, pane, func(st *api.GitState) bool { return strings.HasPrefix(st.Notice, "Committed ") })
	if len(st.Changes) != 1 || st.Changes[0].Path != "a.txt" || st.Error != "" {
		t.Fatalf("after commit %+v, want only a.txt changed", st)
	}
	if who := gittest.Run(t, repo, "log", "-1", "--format=%an <%ae>|%B"); who != "Test <test@example.com>|add b" {
		t.Errorf("commit %q, want the user's identity and the message alone", who)
	}
}

func TestGitPaneRefusesConflictMarkers(t *testing.T) {
	repo := t.TempDir()
	gittest.Repo(t, repo)
	writeFile(t, repo, "a.txt", "<<<<<<< HEAD\nlocal\n=======\nremote\n>>>>>>> remote\n")
	s := New(testOptions())
	t.Cleanup(s.Close)
	c := connect(t, s, 120, 30)
	pane := openGitPane(t, c, repo)
	waitGit(t, c, pane, func(st *api.GitState) bool {
		return len(st.Changes) == 1 && st.Changes[0].Path == "a.txt" && !st.Loading
	})

	c.Send(&api.SidePaneAction{Pane: pane, Action: api.GitActStage, Args: map[string]string{api.ArgGitPath: "a.txt"}})
	st := waitGit(t, c, pane, func(st *api.GitState) bool {
		return !st.Loading && strings.Contains(st.Error, "conflict markers remain")
	})
	if !strings.Contains(st.Error, "a.txt") {
		t.Fatalf("error %q does not name the file", st.Error)
	}
}

// TestGitPaneDiffFollowsStage: staging the file whose diff is open shows
// its staged diff, not an empty one, and stage all stages every change.
func TestGitPaneDiffFollowsStage(t *testing.T) {
	repo := t.TempDir()
	gittest.Repo(t, repo)
	writeFile(t, repo, "a.txt", "changed\n")
	writeFile(t, repo, "b.txt", "new\n")
	s := New(testOptions())
	t.Cleanup(s.Close)
	c := connect(t, s, 120, 30)
	pane := openGitPane(t, c, repo)
	waitGit(t, c, pane, func(st *api.GitState) bool { return len(st.Changes) == 2 })

	c.Send(&api.SidePaneAction{Pane: pane, Action: api.GitActDiff, Args: map[string]string{api.ArgGitPath: "a.txt"}})
	waitGit(t, c, pane, func(st *api.GitState) bool { return st.Diff != nil && !st.Loading })
	c.Send(&api.SidePaneAction{Pane: pane, Action: api.GitActStage, Args: map[string]string{api.ArgGitPath: "a.txt"}})
	st := waitGit(t, c, pane, func(st *api.GitState) bool { return !st.Loading && st.Diff != nil && st.Diff.Staged })
	if !hasDiffLine(st.Diff, api.GitLineAdd, "changed") {
		t.Errorf("staged diff %+v", st.Diff)
	}

	c.Send(&api.SidePaneAction{Pane: pane, Action: api.GitActStageAll})
	waitGit(t, c, pane, func(st *api.GitState) bool {
		return !st.Loading && len(st.Changes) == 2 && st.Changes[0].Staged() && st.Changes[1].Staged() && !st.Changes[0].Unstaged() && !st.Changes[1].Unstaged()
	})
}

// TestGitPaneCommitFails: a failed commit shows git's own words in Error,
// and the pane goes on working.
func TestGitPaneCommitFails(t *testing.T) {
	repo := t.TempDir()
	gittest.Repo(t, repo)
	s := New(testOptions())
	t.Cleanup(s.Close)
	c := connect(t, s, 120, 30)
	pane := openGitPane(t, c, repo)
	waitGit(t, c, pane, func(st *api.GitState) bool { return st.Branch == "main" })
	c.Send(&api.SidePaneAction{Pane: pane, Action: api.GitActCommit, Args: map[string]string{api.ArgGitMessage: "nothing"}})
	st := waitGit(t, c, pane, func(st *api.GitState) bool { return st.Error != "" })
	if !strings.Contains(st.Error, "git commit") {
		t.Errorf("error %q, want git's commit failure", st.Error)
	}
}

// TestGitPaneNotRepo: a folder in no repository says so.
func TestGitPaneNotRepo(t *testing.T) {
	dir := t.TempDir()
	gittest.Isolate(t)
	s := New(testOptions())
	t.Cleanup(s.Close)
	c := connect(t, s, 120, 30)
	pane := openGitPane(t, c, dir)
	if st := waitGit(t, c, pane, func(st *api.GitState) bool { return st.NotRepo }); len(st.Changes) != 0 || st.Error != "" {
		t.Errorf("state %+v", st)
	}
}

// TestGitPaneDeletedFolder: opening Git from a chat whose folder was removed
// keeps that folder and reports why it cannot be read.
func TestGitPaneDeletedFolder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "gone")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	s, _, _ := newChatServer(t)
	c := connect(t, s, 120, 30)
	c.Send(&api.Attach{Session: "deleted", Create: true, Dir: dir})
	first := chatIn(nextLayout(t, c, func(l *api.Layout) bool { return chatIn(l) != 0 }))
	c.WaitChat(first, func(*api.ChatSnapshot) bool { return true })
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	c.Send(&api.Command{Op: api.OpOpen, Target: first, Args: map[string]string{api.ArgKind: api.PaneGit}})
	l := nextLayout(t, c, func(l *api.Layout) bool { return len(shownPanes(l)) == 2 })
	for _, p := range shownPanes(l) {
		if p.Kind != api.PaneGit {
			continue
		}
		st := waitGit(t, c, p.ID, func(st *api.GitState) bool { return !st.Loading })
		_, folderErr := os.Stat(dir)
		if folderErr == nil || st.Folder != dir || st.NotRepo || st.Error != folderErr.Error() {
			t.Fatalf("state %+v, want the deleted folder's error", st)
		}
		return
	}
	t.Fatal("no Git pane")
}

// TestGitPaneActionRefused: an action that cannot run is refused before
// git starts.
func TestGitPaneActionRefused(t *testing.T) {
	repo := t.TempDir()
	gittest.Repo(t, repo)
	s := New(testOptions())
	t.Cleanup(s.Close)
	c := connect(t, s, 120, 30)
	pane := openGitPane(t, c, repo)
	// The initial state is sent after the layout. Drain it before Reply reads
	// the invalid action's error from the same connection.
	waitGit(t, c, pane, func(st *api.GitState) bool { return !st.Loading })
	for _, a := range []*api.SidePaneAction{
		{Pane: pane, Action: api.GitActCommit, Args: map[string]string{api.ArgGitMessage: " "}},
		{Pane: pane, Action: api.GitActStage},
		{Pane: pane, Action: "discard", Args: map[string]string{api.ArgGitPath: "a.txt"}},
	} {
		c.Send(a)
		if _, e := apitest.Reply[*api.SidePaneState](c); e == nil || e.Code != api.CodeCommandFailed {
			t.Errorf("%s answered %v, want a command failure", a.Action, e)
		}
	}
}

func hasDiffLine(d *api.GitDiff, kind, text string) bool {
	for _, l := range d.Lines {
		if l.Kind == kind && l.Text == text {
			return true
		}
	}
	return false
}

// TestCheckGitAction: each action's arguments are checked.
func TestCheckGitAction(t *testing.T) {
	long := strings.Repeat("x", api.MaxCommitMessage+1)
	for _, tt := range []struct {
		action string
		args   map[string]string
		ok     bool
	}{
		{api.GitActRefresh, nil, true},
		{api.GitActStageAll, nil, true},
		{api.GitActStage, map[string]string{api.ArgGitPath: "a"}, true},
		{api.GitActRemoveWorktree, map[string]string{api.ArgGitPath: "/repo/.worktrees/a"}, true},
		{api.GitActRemoveWorktree, nil, false},
		{api.GitActStage, nil, false},
		{api.GitActDiff, map[string]string{api.ArgGitPath: "a", api.ArgGitStaged: "true"}, true},
		{api.GitActCommit, map[string]string{api.ArgGitMessage: "m"}, true},
		{api.GitActCommit, map[string]string{api.ArgGitMessage: long}, false},
		{"discard", nil, false},
	} {
		if err := checkGitAction(tt.action, tt.args); (err == nil) != tt.ok {
			t.Errorf("%s %v: %v, want ok %v", tt.action, tt.args, err, tt.ok)
		}
	}
	if err := checkGitAction(api.GitActCommit, map[string]string{api.ArgGitMessage: "\n"}); !errors.Is(err, git.ErrEmptyMessage) {
		t.Errorf("blank message: %v", err)
	}
}

// TestFitGitState: a state too big for a frame loses diff rows first, then
// changes, and says so.
func TestFitGitState(t *testing.T) {
	big := strings.Repeat("\x01", 2000) // six bytes each as JSON
	st := api.GitState{Diff: &api.GitDiff{Path: "a"}}
	for range 200 {
		st.Diff.Lines = append(st.Diff.Lines, api.GitDiffLine{Kind: api.GitLineAdd, Text: big})
		st.Changes = append(st.Changes, api.GitChange{Path: big, Work: "M"})
	}
	fitGitState(&st)
	if size(&st) > gitStateBudget {
		t.Fatalf("still %d bytes", size(&st))
	}
	if !st.Diff.Cut || len(st.Diff.Lines) != 0 || st.Omitted == 0 || len(st.Changes)+st.Omitted != 200 {
		t.Errorf("cut %v, %d lines, %d changes, %d omitted", st.Diff.Cut, len(st.Diff.Lines), len(st.Changes), st.Omitted)
	}
}

// TestSideKindsOverride: a test's kind takes the place of Snow's own kind
// of its name, and others are added.
func TestSideKindsOverride(t *testing.T) {
	open := func(sideContext) (sidePane, error) { return nil, nil }
	got := sideKinds([]sideKind{{Name: api.PaneGit, Title: "Fake", Open: open}, {Name: "note", Open: open}})
	if len(got) != 9 || got[0].Title != "Fake" || got[1].Name != api.PaneFiles ||
		got[2].Name != api.PaneViewer || got[3].Name != api.PaneUsage ||
		got[4].Name != api.PaneContext || got[5].Name != api.PaneSkills || got[6].Name != api.PaneAgents ||
		got[7].Name != api.PaneSidebar || got[8].Name != "note" {
		t.Errorf("kinds %+v", got)
	}
}

// TestGitPaneWorktreeList: the pane lists the repository's worktrees from
// real git, the main checkout first, with each branch.
func TestGitPaneWorktreeList(t *testing.T) {
	repo := t.TempDir()
	gittest.Repo(t, repo)
	linked := filepath.Join(t.TempDir(), "linked")
	gittest.Run(t, repo, "worktree", "add", "-q", "-b", "agent/1", linked)
	s := New(testOptions())
	t.Cleanup(s.Close)
	c := connect(t, s, 120, 30)
	pane := openGitPane(t, c, repo)
	st := waitGit(t, c, pane, func(st *api.GitState) bool { return len(st.Worktrees) == 2 })
	if !st.Worktrees[0].Main || st.Worktrees[0].Branch != "main" || st.Worktrees[1].Branch != "agent/1" {
		t.Fatalf("worktrees %+v", st.Worktrees)
	}
	if !samePathForTest(st.Worktrees[1].Path, linked) {
		t.Errorf("linked worktree at %s, want %s", st.Worktrees[1].Path, linked)
	}
}

// samePathForTest compares a path git listed with one the test made, which
// may differ by symlinks, such as macOS's /var and /private/var.
func samePathForTest(a, b string) bool {
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	return errA == nil && errB == nil && strings.EqualFold(ra, rb)
}

// TestNewPaneFromSidePane: a pane opened from a git pane runs with the
// profile of the pane the git pane opened from, so a terminal for a WSL
// worktree starts in that distribution. The git pane is still no agent.
func TestNewPaneFromSidePane(t *testing.T) {
	dir := t.TempDir()
	gittest.Isolate(t)
	var asked []string
	opts := testOptions()
	shell := opts.Spec
	opts.Spec = func(profile, d string) (term.Spec, string, error) {
		asked = append(asked, profile)
		spec, name, err := shell(profile, d)
		if profile != "" {
			name = profile
		}
		return spec, name, err
	}
	s := New(opts)
	t.Cleanup(s.Close)
	c := connect(t, s, 120, 30)
	c.Send(&api.Attach{Session: "git", Create: true, Dir: dir})
	first := shownPanes(nextLayout(t, c, func(*api.Layout) bool { return true }))[0].ID
	c.Send(&api.Command{Op: api.OpSplit, Target: first, Args: map[string]string{api.ArgDir: api.DirRight, api.ArgProfile: "work"}})
	work := 0
	for _, p := range shownPanes(nextLayout(t, c, func(l *api.Layout) bool { return len(shownPanes(l)) == 2 })) {
		if p.ID != first {
			work = p.ID
		}
	}
	c.Send(&api.Command{Op: api.OpSplit, Target: work, Args: map[string]string{api.ArgDir: api.DirDown, api.ArgKind: api.PaneGit}})
	nextLayout(t, c, func(l *api.Layout) bool { return len(shownPanes(l)) == 3 })
	c.Send(&api.Command{Op: api.OpNewWindow, Args: map[string]string{api.ArgKind: api.PaneTerminal, api.ArgFolder: dir}})
	nextLayout(t, c, func(l *api.Layout) bool { return len(l.Windows) == 2 })
	var last string
	s.call(func(*state) {})
	if len(asked) > 0 {
		last = asked[len(asked)-1]
	}
	if last != "work" {
		t.Errorf("the new window's terminal asked for profile %q, want work (asked %q)", last, asked)
	}
	for _, a := range c.WaitAgents(func([]api.AgentInfo) bool { return true }) {
		if a.Kind == api.PaneGit {
			t.Errorf("the git pane is listed as an agent: %+v", a)
		}
	}
}

// commitByHook reports a hook pair around an agent's git commit in pane,
// as snow hook sends it: HEAD before the call, then HEAD and its parent.
func commitByHook(t *testing.T, c *apitest.Client, pane int, before, after, parent string) {
	t.Helper()
	at := time.Now()
	c.Send(&api.AgentState{Pane: pane, State: api.AgentWorking, At: at, Commit: &api.AgentCommit{Phase: api.CommitBefore, Before: before}})
	c.Send(&api.AgentState{Pane: pane, State: api.AgentWorking, At: at.Add(time.Millisecond), Commit: &api.AgentCommit{Phase: api.CommitAfter, After: after, Parent: parent}})
}

// gitAndTerminal opens a git pane on dir and returns it with the terminal
// pane beside it.
func gitAndTerminal(t *testing.T, c *apitest.Client, dir string) (git, terminal int) {
	t.Helper()
	c.Send(&api.Attach{Session: "git", Create: true, Dir: dir})
	terminal = shownPanes(nextLayout(t, c, func(*api.Layout) bool { return true }))[0].ID
	c.Send(&api.Command{Op: api.OpSplit, Target: terminal, Args: map[string]string{api.ArgDir: api.DirRight, api.ArgKind: api.PaneGit}})
	for _, p := range shownPanes(nextLayout(t, c, func(l *api.Layout) bool { return len(shownPanes(l)) == 2 })) {
		if p.Kind == api.PaneGit {
			git = p.ID
		}
	}
	return git, terminal
}

func commitFile(t *testing.T, dir, name string) string {
	t.Helper()
	writeFile(t, dir, name, name+"\n")
	gittest.Run(t, dir, "add", name)
	gittest.Run(t, dir, "commit", "-q", "-m", "add "+name)
	return gittest.Run(t, dir, "rev-parse", "HEAD")
}

// TestHistoryObservedAttribution: a commit gets an agent's mark only when
// the agent's hooks saw HEAD move onto it by exactly one commit. A report
// whose parent is not the HEAD seen before the call marks nothing.
func TestHistoryObservedAttribution(t *testing.T) {
	dir := t.TempDir()
	gittest.Repo(t, dir)
	s := newTestServer(t)
	c := connect(t, s, 120, 30)
	git, term := gitAndTerminal(t, c, dir)

	base := gittest.Run(t, dir, "rev-parse", "HEAD")
	agent := commitFile(t, dir, "agent.txt")
	commitByHook(t, c, term, base, agent, base)
	other := commitFile(t, dir, "other.txt")
	// The parent does not match what the hook saw before: no proof.
	commitByHook(t, c, term, base, other, agent)
	c.Send(&api.SidePaneAction{Pane: git, Action: api.GitActRefresh})

	st := waitGit(t, c, git, func(st *api.GitState) bool {
		return len(st.History) == 3 && st.History[1].Agent != ""
	})
	for _, cm := range st.History {
		if marked := cm.Agent != ""; marked != (cm.Hash == agent) {
			t.Errorf("%s %q: agent %q", cm.Short, cm.Subject, cm.Agent)
		}
	}
	if a := st.History[1].Agent; !strings.HasPrefix(a, "window ") {
		t.Errorf("the agent's commit is marked %q, want its window", a)
	}
}

// TestHistoryUnknownAttribution: commits made outside Snow's hooks, and
// commits only a hook's text names, stay unassigned; the history keeps
// git's own author and subject.
func TestHistoryUnknownAttribution(t *testing.T) {
	dir := t.TempDir()
	gittest.Repo(t, dir)
	s := newTestServer(t)
	c := connect(t, s, 120, 30)
	git, term := gitAndTerminal(t, c, dir)
	before := gittest.Run(t, dir, "rev-parse", "HEAD")
	// A hook that saw HEAD before a call, and no read after it.
	c.Send(&api.AgentState{Pane: term, State: api.AgentWorking, At: time.Now(), Commit: &api.AgentCommit{Phase: api.CommitBefore, Before: before}})
	writeFile(t, dir, "x.txt", "x\n")
	gittest.Run(t, dir, "add", "x.txt")
	gittest.Run(t, dir, "commit", "-q", "-m", "Co-Authored-By: an agent")
	c.Send(&api.SidePaneAction{Pane: git, Action: api.GitActRefresh})
	st := waitGit(t, c, git, func(st *api.GitState) bool { return len(st.History) == 2 })
	for _, cm := range st.History {
		if cm.Agent != "" {
			t.Errorf("%s %q is marked %q", cm.Short, cm.Subject, cm.Agent)
		}
		if cm.Author != "Test" || cm.When.IsZero() || cm.Short == "" {
			t.Errorf("commit %+v lost git's metadata", cm)
		}
	}
}

// TestCommitMarksBound: the oldest mark goes when the marks are full.
func TestCommitMarksBound(t *testing.T) {
	var m commitMarks
	for i := range maxCommitMarks + 1 {
		m.add(fmt.Sprintf("%040x", i), "a")
	}
	if m.agent(fmt.Sprintf("%040x", 0)) != "" || m.agent(fmt.Sprintf("%040x", maxCommitMarks)) != "a" || len(m.by) != maxCommitMarks {
		t.Errorf("%d marks; oldest %q", len(m.by), m.agent(fmt.Sprintf("%040x", 0)))
	}
}

// TestGitPaneLoadingWhileJobsWait: a state the worker read before a job
// keeps the pane loading until the job's answer, so the client does not
// take an old read as the commit's outcome.
func TestGitPaneLoadingWhileJobsWait(t *testing.T) {
	p := &gitPane{jobs: make(chan gitJob, gitJobs)}
	if err := p.Act(api.GitActCommit, map[string]string{api.ArgGitMessage: "m"}); err != nil {
		t.Fatal(err)
	}
	p.take(api.GitState{Branch: "main"}, false)
	if !p.state.Loading {
		t.Fatal("a poll's state cleared loading while the commit waits")
	}
	p.take(api.GitState{Branch: "main", Notice: "Committed abc"}, true)
	if p.state.Loading {
		t.Fatal("the commit's answer left the pane loading")
	}
}

// TestHistoryStaleEvidence: HEAD seen before a git commit that never
// reported back is not evidence for a later call whose own read before it
// failed, nor after any other hook; a commit made on top meanwhile stays
// unknown.
func TestHistoryStaleEvidence(t *testing.T) {
	dir := t.TempDir()
	gittest.Repo(t, dir)
	s := newTestServer(t)
	c := connect(t, s, 120, 30)
	git, term := gitAndTerminal(t, c, dir)
	base := gittest.Run(t, dir, "rev-parse", "HEAD")
	at := time.Now()
	report := func(cm *api.AgentCommit) {
		at = at.Add(time.Millisecond)
		c.Send(&api.AgentState{Pane: term, State: api.AgentWorking, At: at, Commit: cm})
	}
	// A git commit that failed: Claude Code sends no PostToolUse.
	report(&api.AgentCommit{Phase: api.CommitBefore, Before: base})
	user := commitFile(t, dir, "user.txt")
	// The next call's read before it failed.
	report(&api.AgentCommit{Phase: api.CommitBefore})
	report(&api.AgentCommit{Phase: api.CommitAfter, After: user, Parent: base})
	// Evidence, then another hook between it and the read after.
	report(&api.AgentCommit{Phase: api.CommitBefore, Before: base})
	report(nil)
	report(&api.AgentCommit{Phase: api.CommitAfter, After: user, Parent: base})
	c.Send(&api.SidePaneAction{Pane: git, Action: api.GitActRefresh})
	st := waitGit(t, c, git, func(st *api.GitState) bool { return len(st.History) == 2 && !st.Loading })
	if st.History[0].Agent != "" {
		t.Errorf("%s is marked %q on stale evidence", st.History[0].Short, st.History[0].Agent)
	}
}

// TestGitPaneRemoveWorktree removes a clean linked worktree and refuses a dirty one.
func TestGitPaneRemoveWorktree(t *testing.T) {
	repo := t.TempDir()
	gittest.Repo(t, repo)
	clean, err := (worktree.Repo{Path: repo}).Create(context.Background(), "clean")
	if err != nil {
		t.Fatal(err)
	}
	s := New(testOptions())
	t.Cleanup(s.Close)
	c := connect(t, s, 120, 30)
	pane := openGitPane(t, c, repo)
	waitGit(t, c, pane, func(st *api.GitState) bool { return len(st.Worktrees) == 2 })
	c.Send(&api.SidePaneAction{Pane: pane, Action: api.GitActRemoveWorktree, Args: map[string]string{api.ArgGitPath: clean.Path}})
	st := waitGit(t, c, pane, func(st *api.GitState) bool {
		return !st.Loading && strings.HasPrefix(st.Notice, "Removed worktree clean")
	})
	if len(st.Worktrees) != 1 {
		t.Fatalf("worktrees after remove: %+v", st.Worktrees)
	}
	if _, err := os.Stat(clean.Path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("removed worktree still exists (stat error %v)", err)
	}

	dirty, err := (worktree.Repo{Path: repo}).Create(context.Background(), "dirty")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, dirty.Path, "untracked.txt", "keep me\n")
	c.Send(&api.SidePaneAction{Pane: pane, Action: api.GitActRefresh})
	waitGit(t, c, pane, func(st *api.GitState) bool { return !st.Loading && len(st.Worktrees) == 2 })
	c.Send(&api.SidePaneAction{Pane: pane, Action: api.GitActRemoveWorktree, Args: map[string]string{api.ArgGitPath: dirty.Path}})
	st = waitGit(t, c, pane, func(st *api.GitState) bool { return !st.Loading && strings.Contains(st.Error, "uncommitted changes") })
	if len(st.Worktrees) != 2 {
		t.Fatalf("dirty worktree disappeared: %+v", st.Worktrees)
	}
	if _, err := os.Stat(dirty.Path); err != nil {
		t.Fatalf("dirty worktree was removed: %v", err)
	}
}

// TestGitPaneRemoveWorktreeInUse refuses the action before it enters the worker queue.
func TestGitPaneRemoveWorktreeInUse(t *testing.T) {
	path := "/repo/.worktrees/agent"
	used := false
	p := &gitPane{
		state: api.GitState{Worktrees: []api.GitWorktree{{Path: path, Branch: "agent"}}},
		jobs:  make(chan gitJob, 1),
		worktreeInUse: func(got string) bool {
			used = true
			return got == path
		},
	}
	err := p.Act(api.GitActRemoveWorktree, map[string]string{api.ArgGitPath: path})
	if err == nil || !strings.Contains(err.Error(), "a pane is using it") {
		t.Fatalf("Act error = %v, want active pane refusal", err)
	}
	if len(p.jobs) != 0 {
		t.Fatal("remove job was queued for an active worktree")
	}

	used = false
	alias := strings.ToUpper(path)
	err = p.Act(api.GitActRemoveWorktree, map[string]string{api.ArgGitPath: alias})
	if err == nil || !strings.Contains(err.Error(), "current worktree list") || used {
		t.Fatalf("Act accepted a path alias: error=%v, active check called=%v", err, used)
	}
	if len(p.jobs) != 0 {
		t.Fatal("remove job was queued for a path alias")
	}
}

func TestStateReportsWorktreeInUse(t *testing.T) {
	st := &state{sessions: map[string]*session{"s": {windows: []*window{{panes: map[int]*pane{1: {worktree: `C:\src\agent`}}}}}}}
	if !st.worktreeInUse("C:/src/agent") || st.worktreeInUse("C:/src/other") {
		t.Fatal("worktree ownership lookup did not match the active pane")
	}
	caseAlias := st.worktreeInUse("c:/SRC/AGENT")
	if (runtime.GOOS == "windows" || runtime.GOOS == "darwin") != caseAlias {
		t.Fatalf("case alias match = %v on %s", caseAlias, runtime.GOOS)
	}
}
