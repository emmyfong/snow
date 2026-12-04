package server

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/emmyfong/snow/internal/layout"
	"github.com/emmyfong/snow/internal/shell"
	"github.com/emmyfong/snow/internal/term"
	"github.com/emmyfong/snow/pkg/api"
)

// sessionChoice decodes dialog options so the regression also runs before
// Attach knows the additive fields.
func sessionChoice(t *testing.T, name, dir, kind string) *api.Attach {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"session": name, "create": true, "dir": dir, "first_kind": kind, "skip_project_layout": true})
	if err != nil {
		t.Fatal(err)
	}
	var request api.Attach
	if err := json.Unmarshal(raw, &request); err != nil {
		t.Fatal(err)
	}
	return &request
}

func TestPlainShellStartsWithoutChat(t *testing.T) {
	s, h, store := newHeldServer(t)
	c := connect(t, s, 100, 30)
	c.Send(sessionChoice(t, "plain", t.TempDir(), api.PaneTerminal))
	l := nextLayout(t, c, func(*api.Layout) bool { return true })
	panes := shownPanes(l)
	if len(panes) != 1 || panes[0].Kind != api.PaneTerminal {
		t.Fatalf("panes %+v, want one terminal", panes)
	}
	if name := windowName(l); name != shellProfile() {
		t.Errorf("window name %q, want first pane profile %q", name, shellProfile())
	}
	if starts := h.calls.Load(); starts != 0 {
		t.Errorf("%d chat starts, want none", starts)
	}
	conversations, err := store.ListAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(conversations) != 0 {
		t.Errorf("%d conversations, want none", len(conversations))
	}
}

func TestPlainShellDoesNotSaveProjectLayout(t *testing.T) {
	dir := t.TempDir()
	s, _ := projectServer(t)
	c := connect(t, s, 100, 30)
	c.Send(sessionChoice(t, "plain", dir, api.PaneTerminal))
	l := nextLayout(t, c, func(*api.Layout) bool { return true })
	if panes := shownPanes(l); len(panes) != 1 || panes[0].Kind != api.PaneTerminal {
		t.Fatalf("panes %+v, want one terminal", panes)
	}
	// A second attach is handled after the first creation. It must still
	// use the default Chat path in this folder.
	l, _ = openIn(t, c, "typed", dir)
	if panes := shownPanes(l); len(panes) != 1 || panes[0].Kind != api.PaneChat {
		t.Fatalf("later session panes %+v, want one chat", panes)
	}
	// Close flushes pending project saves, so a delayed write cannot pass
	// this check before its timer fires.
	s.Close()
	entries, err := os.ReadDir(s.opts.ProjectsDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("project files %v, want none without a layout change", entries)
	}
}

func TestExplicitNoLayoutSkipsRememberedLayout(t *testing.T) {
	for _, kind := range []string{api.PaneTerminal, api.PaneChat} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			s, projects := projectServer(t)
			tmpl := layout.Template{Axis: layout.Horizontal, Ratios: []float64{0.5, 0.5}, Children: []layout.Template{
				{Kind: api.PaneViewer}, {Kind: api.PaneChat},
			}}
			writeProject(t, projects, dir, tmpl)
			c := connect(t, s, 100, 30)
			c.Send(sessionChoice(t, "explicit", dir, kind))
			l := nextLayout(t, c, func(*api.Layout) bool { return true })
			if panes := shownPanes(l); len(panes) != 1 || panes[0].Kind != kind {
				t.Fatalf("panes %+v, want one %s", panes, kind)
			}
			l, _ = openIn(t, c, "typed", dir)
			var kinds []string
			for _, pane := range shownPanes(l) {
				kinds = append(kinds, pane.Kind)
			}
			if !reflect.DeepEqual(kinds, tmpl.Kinds()) {
				t.Errorf("later default session kinds %v, want remembered %v", kinds, tmpl.Kinds())
			}
		})
	}
}

func TestPlainShellUsesShellProfile(t *testing.T) {
	for _, tt := range []struct {
		name, profile, want string
		hostAvailable       bool
	}{
		{name: "host", want: "host shell", hostAvailable: true},
		{name: "unavailable host"},
		{name: "selected", profile: "Ubuntu", want: "Ubuntu", hostAvailable: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, _, _ := newChatServer(t)
			s.launch.shell = func(string) (shell.Profile, bool) {
				return shell.Profile{Name: "host shell"}, tt.hostAvailable
			}
			spec := s.launch.spec
			s.launch.spec = func(profile, dir string) (term.Spec, string, error) {
				program, _, err := spec(profile, dir)
				return program, profile, err
			}
			c := connect(t, s, 100, 30)
			request := sessionChoice(t, "plain", t.TempDir(), api.PaneTerminal)
			request.Profile = tt.profile
			c.Send(request)
			if tt.want == "" {
				if err := nextError(t, c); err.Code != api.CodeAttachFailed || !strings.Contains(err.Message, "shell for the default profile is unavailable") {
					t.Fatalf("refusal %+v, want unavailable host shell", err)
				}
				return
			}
			l := nextLayout(t, c, func(*api.Layout) bool { return true })
			if panes := shownPanes(l); len(panes) != 1 || panes[0].Kind != api.PaneTerminal || panes[0].Profile != tt.want || windowName(l) != tt.want {
				t.Fatalf("layout %+v, want a terminal with profile and name %q", l, tt.want)
			}
		})
	}
}

func TestSessionChoicesDoNotChangeRunningSession(t *testing.T) {
	s, _, _ := newChatServer(t)
	c := connect(t, s, 100, 30)
	chat := openChat(t, c)
	c.Send(sessionChoice(t, "work", t.TempDir(), api.PaneTerminal))
	l := nextLayout(t, c, func(*api.Layout) bool { return true })
	if panes := shownPanes(l); len(panes) != 1 || panes[0].ID != chat || panes[0].Kind != api.PaneChat {
		t.Fatalf("reattach changed running panes: %+v", panes)
	}
}

func TestWelcomeAdvertisesSessionStartChoices(t *testing.T) {
	s := newTestServer(t)
	c := connect(t, s, 80, 24)
	message, err := api.ReadFrame(bytes.NewReader(c.Received()))
	if err != nil {
		t.Fatal(err)
	}
	welcome, ok := message.(*api.Welcome)
	if !ok || !welcome.SessionStartChoices || welcome.Protocol != api.ProtocolVersion {
		t.Fatalf("handshake %+v, want session start choices on protocol %d", message, api.ProtocolVersion)
	}
}
