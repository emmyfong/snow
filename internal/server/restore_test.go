package server

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/emmyfong/snow/internal/apitest"
	"github.com/emmyfong/snow/internal/layout"
	"github.com/emmyfong/snow/internal/store"
	"github.com/emmyfong/snow/internal/term"
	"github.com/emmyfong/snow/pkg/api"
)

// restoreServer starts a server over dir, where earlier snapshots wait.
// dirs records the folder each pane was started in.
func restoreServer(t *testing.T, dir string) (*Server, *startedDirs) {
	t.Helper()
	opts := testOptions()
	opts.SessionsDir = dir
	opts.saveDelay = 20 * time.Millisecond
	opts.busyEvery = time.Hour
	dirs := &startedDirs{}
	spec := opts.Spec
	opts.Spec = func(profile, d string) (term.Spec, string, error) {
		s, name, err := spec(profile, d)
		if d != "" || profile != "" {
			dirs.add(s.Dir) // the launcher's own probe passes neither
		}
		return s, name, err
	}
	s := New(opts)
	t.Cleanup(s.Close)
	return s, dirs
}

type startedDirs struct {
	mu   sync.Mutex
	dirs []string
}

func (d *startedDirs) add(dir string) { d.mu.Lock(); d.dirs = append(d.dirs, dir); d.mu.Unlock() }
func (d *startedDirs) list() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string(nil), d.dirs...)
}

// writeSnapshot saves snap in dir, as an earlier server would have.
func writeSnapshot(t *testing.T, dir string, snap store.Snapshot) {
	t.Helper()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Save(snap); err != nil {
		t.Fatal(err)
	}
}

// twoPanes is a saved session "api": one window split into panes 7 and 9.
func twoPanes(t *testing.T, folder string, lines ...string) store.Snapshot {
	t.Helper()
	tree := layout.New(7)
	if err := tree.Split(7, layout.Right, 9); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(tree)
	if err != nil {
		t.Fatal(err)
	}
	return store.Snapshot{Name: "api", Windows: []store.Window{{
		Index: 2, Name: "dev", Layout: raw, Focused: 9,
		Panes: []store.Pane{{ID: 7, Profile: "sh", Folder: folder, Scrollback: lines}, {ID: 9, Profile: "no-such-profile"}},
	}}}
}

func TestSavedSessionsAreListed(t *testing.T) {
	dir := t.TempDir()
	writeSnapshot(t, dir, twoPanes(t, ""))
	s, _ := restoreServer(t, dir)
	c := apitest.New(t, dialPipe(s), 80, 24)
	m, _ := c.Next(5 * time.Second)
	l, ok := m.(*api.SessionList)
	if !ok || len(l.Sessions) != 1 || l.Sessions[0].Name != "api" || l.Sessions[0].State != api.StateSaved || l.Sessions[0].Windows != 1 {
		t.Fatalf("first message %#v, want api listed as saved", m)
	}
}

// TestRestoreLayout: attaching to a saved session rebuilds its windows with
// the same tree, window number, name, and focus, and starts every pane; a
// profile that no longer exists starts the default.
func TestRestoreLayout(t *testing.T) {
	dir := t.TempDir()
	writeSnapshot(t, dir, twoPanes(t, ""))
	s, _ := restoreServer(t, dir)
	c := connect(t, s, 80, 24)
	c.Send(&api.Attach{Session: "api"})
	l := nextLayout(t, c, func(*api.Layout) bool { return true })
	if l.Session != "api" || len(l.Windows) != 1 || l.Windows[0].Index != 2 || l.Windows[0].Name != "dev" || len(l.Windows[0].Panes) != 2 {
		t.Fatalf("layout %+v, want window 2 'dev' with two panes", l)
	}
	left, right := l.Windows[0].Panes[0], l.Windows[0].Panes[1]
	if left.Rect.X >= right.Rect.X || left.Rect.Y != right.Rect.Y || !right.Focused {
		t.Fatalf("panes %+v and %+v, want side by side with the right one focused", left, right)
	}
	if left.Rect.Y != 1 || right.Rect.Y != 1 || left.Rect.H != 21 || right.Rect.H != 21 {
		t.Fatalf("restored pane content did not reserve the header: %+v, %+v", left.Rect, right.Rect)
	}
	if right.Profile == "no-such-profile" || right.Profile == "" {
		t.Fatalf("pane with an unknown profile runs %q, want the default", right.Profile)
	}
}

func TestRestoreLegacyNameWithSlash(t *testing.T) {
	dir := t.TempDir()
	snap := twoPanes(t, "")
	snap.Name = "x/y"
	writeSnapshot(t, dir, snap)
	s, _ := restoreServer(t, dir)
	c := connect(t, s, 80, 24)
	c.Send(&api.Attach{Session: "x/y"})
	l := nextLayout(t, c, func(l *api.Layout) bool { return l.Session == "x/y" })
	if l.Session != "x/y" {
		t.Fatalf("attached session %q, want legacy name x/y", l.Session)
	}
}

// TestRestoreSidePaneWithoutChat: a saved conversation pane opens with a
// note when chat is off, instead of failing the whole session restore.
func TestRestoreSidePaneWithoutChat(t *testing.T) {
	dir := t.TempDir()
	tree := layout.New(7)
	raw, err := json.Marshal(tree)
	if err != nil {
		t.Fatal(err)
	}
	writeSnapshot(t, dir, store.Snapshot{Name: "api", Windows: []store.Window{{
		Index: 1, Name: "dev", Layout: raw, Focused: 7,
		Panes: []store.Pane{{ID: 7, Kind: api.PaneUsage, Profile: shellProfile(), Folder: t.TempDir()}},
	}}})
	s, _ := restoreServer(t, dir)
	c := connect(t, s, 100, 30)
	c.Send(&api.Attach{Session: "api"})
	l := nextLayout(t, c, func(l *api.Layout) bool { return len(shownPanes(l)) == 1 })
	id := shownPanes(l)[0].ID
	st := usageState(t, c.WaitSide(id, func(s *api.SidePaneState) bool {
		var u api.UsageState
		return api.DecodeSideState(s, &u) == nil && u.Error != ""
	}))
	if !strings.Contains(st.Error, "Chat is off") {
		t.Fatalf("state %+v; want the chat-off note", st)
	}
}

func TestRestoreSideDefaultProfile(t *testing.T) {
	dir, folder := t.TempDir(), t.TempDir()
	snap := twoPanes(t, folder)
	snap.Windows[0].Panes[1] = store.Pane{ID: 9, Kind: "note", Folder: folder}
	writeSnapshot(t, dir, snap)
	distros := make(chan string, 1)
	opts := testOptions()
	opts.SessionsDir = dir
	opts.sideKinds = []sideKind{{Name: "note", Title: "Note", Open: func(ctx sideContext) (sidePane, error) {
		distros <- ctx.Distro
		return &notePane{closed: new(atomic.Int32)}, nil
	}}}
	s := New(opts)
	t.Cleanup(s.Close)
	setDefaultWSLProfile(s)
	c := connect(t, s, 80, 24)
	c.Send(&api.Attach{Session: "api"})
	nextLayout(t, c, func(l *api.Layout) bool { return len(l.Windows) == 1 && len(l.Windows[0].Panes) == 2 })
	if got := <-distros; got != "Ubuntu" {
		t.Fatalf("restored side pane distro %q, want Ubuntu", got)
	}
}

func TestRestoreFolderFallback(t *testing.T) {
	dir := t.TempDir()
	here := t.TempDir()
	gone := filepath.Join(t.TempDir(), "deleted")
	snap := twoPanes(t, here)
	snap.Windows[0].Panes[1].Folder = gone
	writeSnapshot(t, dir, snap)
	s, dirs := restoreServer(t, dir)
	c := connect(t, s, 80, 24)
	c.Send(&api.Attach{Session: "api"})
	nextLayout(t, c, func(*api.Layout) bool { return true })
	home, _ := os.UserHomeDir()
	got := dirs.list()
	if len(got) != 2 || got[0] != here || got[1] != home {
		t.Fatalf("panes started in %v, want %s, then home (%s) for the missing folder", got, here, home)
	}
}

// TestRestoredTerminalCheckpointNotice: the saved lines come back above a divider, and the
// new shell's prompt follows it.
func TestRestoredTerminalCheckpointNotice(t *testing.T) {
	dir := t.TempDir()
	// One pane: the test client keeps one set of rows for every pane.
	writeSnapshot(t, dir, store.Snapshot{Name: "api", Windows: []store.Window{{
		Name: "sh", Panes: []store.Pane{{ID: 1, Profile: "sh", Scrollback: []string{"line from before the reboot"}}},
	}}})
	s, _ := restoreServer(t, dir)
	c := connect(t, s, 160, 24)
	c.Send(&api.Attach{Session: "api"})
	nextLayout(t, c, func(*api.Layout) bool { return true })
	// History, not the screen: on Windows the shell's first clear moves the
	// restored lines into scrollback.
	eventually(t, "fresh shell prompt after saved output", func() bool {
		history := paneHistory(s, "api")
		_, after, found := strings.Cut(history, "line from before the reboot")
		return found && strings.Contains(after, prompt())
	})
	history := paneHistory(s, "api")
	_, after, _ := strings.Cut(history, "line from before the reboot")
	notice, fresh, found := strings.Cut(after, "later output may be missing")
	if !found || !strings.Contains(notice, "saved output") || !strings.Contains(fresh, prompt()) {
		t.Fatalf("want the checkpoint notice between saved output and the new prompt:\n%s", history)
	}
}

func TestCheckpointDividerFitsPane(t *testing.T) {
	saved := time.Date(2026, 12, 15, 14, 30, 0, 0, time.Local)
	if got := checkpointDivider(saved, 7); got != "" {
		t.Fatalf("partial checkpoint marker %q", got)
	}
	for _, width := range []int{8, 20, 24, 38, 58, 78} {
		line := ansi.Strip(checkpointDivider(saved, width))
		if ansi.StringWidth(line) > width || !isRestoredDivider(line) {
			t.Fatalf("%d cells: invalid divider %q", width, line)
		}
		if line != compactGapMarker && !strings.Contains(line, "possible gap") && !strings.Contains(line, "later output may be missing") {
			t.Fatalf("%d cells: missing warning in %q", width, line)
		}
		if width == 78 && !strings.Contains(line, "Dec 15 14:30") {
			t.Fatalf("missing saved time in %q", line)
		}
	}
}

func TestRestoredDividerNotSavedAgain(t *testing.T) {
	for _, width := range []int{160, 24} {
		t.Run(fmt.Sprintf("%d columns", width), func(t *testing.T) {
			dir := t.TempDir()
			const savedLine = "saved shell output"
			const marker = checkpointPrefix
			writeSnapshot(t, dir, store.Snapshot{Name: "api", Windows: []store.Window{{
				Name: "sh", Panes: []store.Pane{{ID: 1, Profile: shellProfile(), Folder: dir, Scrollback: []string{savedLine}}},
			}}})

			for restore := 1; restore <= 2; restore++ {
				s, _ := restoreServer(t, dir)
				c := connect(t, s, width, 24)
				c.Send(&api.Attach{Session: "api"})
				l := nextLayout(t, c, func(*api.Layout) bool { return true })

				var history string
				eventually(t, "divider in the history", func() bool {
					history = paneHistory(s, "api")
					return strings.Contains(history, marker)
				})
				if count := strings.Count(history, marker); count != 1 {
					t.Fatalf("restore %d: got %d dividers, want one:\n%s", restore, count, history)
				}
				divider := strings.Index(history, marker)
				if before := strings.Index(history, savedLine); before < 0 || before >= divider {
					t.Fatalf("restore %d: saved line must precede divider:\n%s", restore, history)
				}
				if width == 24 && restore == 2 {
					eventually(t, "shell prompt after divider", func() bool {
						_, after, _ := strings.Cut(paneHistory(s, "api"), marker)
						return strings.Contains(after, prompt())
					})
					const fullRow = "012345678901234567890123"
					c.Send(&api.Input{Pane: l.Windows[0].Panes[0].ID, Paste: "echo " + fullRow + "wrap-ok\r"})
					eventually(t, "shell output wraps", func() bool {
						return strings.Contains(paneHistory(s, "api"), "\n"+fullRow+"\nwrap-ok")
					})
				}
				s.Close()
			}
		})
	}
}

func TestIsRestoredDivider(t *testing.T) {
	for _, tt := range []struct {
		name string
		line string
		want bool
	}{
		{"plain", "─── restored from Nov 29 15:46 ───", true},
		{"dim", "\x1b[2m─── restored from Nov 29 15:46 ───\x1b[0m", true},
		{"padded", "─── restored from Nov 29 15:46 ───       ", true},
		{"cut at edge", "─── restored from Nov 2", true},
		{"earlier session", "─── restored from an earlier session ───", true},
		{"near miss", "─── restore from Nov 29 15:46 ───", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := isRestoredDivider(tt.line); got != tt.want {
				t.Fatalf("isRestoredDivider(%q) = %v, want %v", tt.line, got, tt.want)
			}
		})
	}
}

func TestKillSavedSession(t *testing.T) {
	dir := t.TempDir()
	writeSnapshot(t, dir, twoPanes(t, ""))
	s, _ := restoreServer(t, dir)
	c := connect(t, s, 80, 24)
	c.Send(&api.KillSession{Session: "api"})
	nextList(t, c, func(l *api.SessionList) bool { return len(l.Sessions) == 0 })
	st, _ := store.Open(dir)
	eventually(t, "file deleted", func() bool { infos, _ := st.List(); return len(infos) == 0 })
}

// dialPipe connects to s over an in-memory pipe and returns the client's end.
func dialPipe(s *Server) net.Conn {
	a, b := net.Pipe()
	go s.serveConn(b)
	return a
}

func TestRenameSavedSession(t *testing.T) {
	dir := t.TempDir()
	writeSnapshot(t, dir, twoPanes(t, ""))
	s, _ := restoreServer(t, dir)
	c := connect(t, s, 80, 24)
	c.Send(&api.RenameSession{Session: "api", Name: "backend"})
	nextList(t, c, func(l *api.SessionList) bool { return hasSession(l, "backend", 0) })
	st, _ := store.Open(dir)
	eventually(t, "file renamed", func() bool {
		infos, _ := st.List()
		return len(infos) == 1 && infos[0].Name == "backend"
	})
	c.Send(&api.Attach{Session: "backend"})
	if l := nextLayout(t, c, func(*api.Layout) bool { return true }); l.Session != "backend" || len(l.Windows[0].Panes) != 2 {
		t.Fatalf("layout %+v, want backend restored with both panes", l)
	}
}

// TestServerStartsWithBrokenFile: a broken snapshot does not stop the
// server or hide the good ones; it moves aside and the session list says
// where it went.
func TestServerStartsWithBrokenFile(t *testing.T) {
	dir := t.TempDir()
	writeSnapshot(t, dir, twoPanes(t, ""))
	if err := os.WriteFile(filepath.Join(dir, "bad.json"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	s, _ := restoreServer(t, dir)
	c := apitest.New(t, dialPipe(s), 80, 24)
	m, _ := c.Next(5 * time.Second)
	l, ok := m.(*api.SessionList)
	if !ok || len(l.Sessions) != 1 || l.Sessions[0].Name != "api" {
		t.Fatalf("first message %#v, want api listed", m)
	}
	if len(l.Notes) != 1 || !strings.Contains(l.Notes[0], "bad.json") || !strings.Contains(l.Notes[0], "unexpected end of JSON input") || !strings.Contains(l.Notes[0], filepath.Join("broken")) {
		t.Fatalf("broken notes %q, want one naming bad.json, its reason, and where it moved", l.Notes)
	}
}

// paneHistory returns the focused pane's whole history in session as plain
// text: its scrollback, then its screen.
func paneHistory(s *Server, session string) string { return paneText(s, session, 0) }

// paneText returns pane id's whole history in session as plain text, or
// the focused pane's when id is 0. Tests read history, not the client's
// screen: the test client keeps one set of rows for every pane, and on
// Windows a shell's first clear moves earlier lines into scrollback.
func paneText(s *Server, session string, id int) string {
	var text string
	s.call(func(st *state) {
		sess, ok := st.sessions[session]
		if !ok {
			return
		}
		w := sess.shown()
		if id == 0 {
			id = w.focused
		}
		_, p := sess.findPane(id)
		if p == nil {
			return
		}
		_, total, _ := p.term.History(0, 0)
		lines, _, _ := p.term.History(0, total)
		text = ansi.Strip(strings.Join(lines, "\n"))
	})
	return text
}

// TestRestoreZoomedWindow: a window saved while a pane was zoomed comes
// back zoomed, and the hidden pane starts at its real size, so its saved
// lines are whole, not wrapped to one cell.
func TestRestoreZoomedWindow(t *testing.T) {
	dir := t.TempDir()
	snap := twoPanes(t, "", "a saved line in the hidden pane")
	tree := layout.New(7)
	if err := tree.Split(7, layout.Right, 9); err != nil {
		t.Fatal(err)
	}
	if err := tree.Zoom(9); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(tree)
	if err != nil {
		t.Fatal(err)
	}
	snap.Windows[0].Layout = raw
	writeSnapshot(t, dir, snap)
	s, _ := restoreServer(t, dir)
	c := connect(t, s, 80, 24)
	c.Send(&api.Attach{Session: "api"})
	l := nextLayout(t, c, func(*api.Layout) bool { return true })
	if !l.Windows[0].Zoomed {
		t.Fatal("the window is no longer zoomed")
	}
	var cols, rows int
	var text string
	s.call(func(st *state) {
		w := st.sessions["api"].shown()
		for id, p := range w.panes {
			if layout.PaneID(id) != w.tree.Zoomed {
				cols, rows = p.term.Size()
				_, total, _ := p.term.History(0, 0)
				lines, _, _ := p.term.History(0, total)
				text = ansi.Strip(strings.Join(lines, "\n"))
			}
		}
	})
	if cols < 10 || rows < 5 || !strings.Contains(text, "a saved line in the hidden pane") {
		t.Fatalf("hidden pane is %dx%d with history %q, want its real size and its line whole", cols, rows, text)
	}
}

// TestNewerSnapshotStaysInPlace: a file from a newer Snow is not moved to
// broken/; the home page says it waits for that version.
func TestNewerSnapshotStaysInPlace(t *testing.T) {
	dir := t.TempDir()
	newer := `{"version":99,"name":"api","windows":[]}`
	if err := os.WriteFile(filepath.Join(dir, "api.json"), []byte(newer), 0o600); err != nil {
		t.Fatal(err)
	}
	s, _ := restoreServer(t, dir)
	c := apitest.New(t, dialPipe(s), 80, 24)
	m, _ := c.Next(5 * time.Second)
	l, ok := m.(*api.SessionList)
	if !ok || len(l.Notes) != 1 || !strings.Contains(l.Notes[0], "newer") {
		t.Fatalf("first message %#v, want a note about a newer snapshot", m)
	}
	if _, err := os.Stat(filepath.Join(dir, "api.json")); err != nil {
		t.Fatalf("the newer file moved: %v", err)
	}
}

// TestAttachAfterSavedFileVanished: a saved file deleted outside Snow is
// dropped from the list, and attaching to it is an ordinary "no session".
func TestAttachAfterSavedFileVanished(t *testing.T) {
	dir := t.TempDir()
	writeSnapshot(t, dir, twoPanes(t, ""))
	s, _ := restoreServer(t, dir)
	if err := os.Remove(filepath.Join(dir, "api.json")); err != nil {
		t.Fatal(err)
	}
	c := connect(t, s, 80, 24)
	c.Send(&api.Attach{Session: "api"})
	if e := nextError(t, c); e.Code != api.CodeNoSession {
		t.Fatalf("attach to a vanished saved session: %+v, want CodeNoSession", e)
	}
}

// TestRestoreUnknownProfile: a saved pane whose profile no longer exists
// runs the default profile.
func TestRestoreUnknownProfile(t *testing.T) {
	dir := t.TempDir()
	writeSnapshot(t, dir, twoPanes(t, ""))
	opts := testOptions()
	opts.SessionsDir = dir
	spec := opts.Spec
	var started []string
	opts.Spec = func(profile, d string) (term.Spec, string, error) {
		if profile != "" && profile != "sh" && profile != "cmd" {
			return term.Spec{}, "", fmt.Errorf("%w: %q", ErrUnknownProfile, profile)
		}
		started = append(started, profile)
		return spec(profile, d)
	}
	s := New(opts)
	t.Cleanup(s.Close)
	c := connect(t, s, 80, 24)
	c.Send(&api.Attach{Session: "api"})
	l := nextLayout(t, c, func(*api.Layout) bool { return true })
	if len(l.Windows[0].Panes) != 2 {
		t.Fatalf("layout %+v, want both panes; the unknown profile's pane should run the default", l)
	}
}
