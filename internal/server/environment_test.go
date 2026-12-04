package server

import (
	"github.com/emmyfong/snow/internal/apitest"
	"github.com/emmyfong/snow/internal/shell"
	"github.com/emmyfong/snow/internal/term"
	"github.com/emmyfong/snow/pkg/api"
	"strings"
	"testing"
	"time"
)

func TestFolderProblem(t *testing.T) {
	for _, tt := range []struct{ folder, distro, want string }{
		{`\\wsl.localhost\Ubuntu\home\u`, "", ""},
		{`\\wsl$\ubuntu\home\u`, "Ubuntu", ""},
		{`C:\work`, "", ""},
		{"/home/u", "Ubuntu", ""},
		{`C:\work`, "Ubuntu", "This folder is on this machine. The environment is WSL Ubuntu. Pick This machine, or change the folder."},
		{`\\wsl.localhost\Debian\home\u`, "Ubuntu", "This folder is in WSL Debian. The environment is WSL Ubuntu. Pick WSL Debian, or change the folder."},
		{`//wsl.localhost/Debian/home/u`, "Ubuntu", "This folder is in WSL Debian. The environment is WSL Ubuntu. Pick WSL Debian, or change the folder."},
		{`//wsl.localhost/ubuntu/home/u`, "Ubuntu", ""},
	} {
		if got := folderProblem(tt.folder, tt.distro); got != tt.want {
			t.Errorf("folderProblem(%q,%q)=%q, want %q", tt.folder, tt.distro, got, tt.want)
		}
	}
}

func environmentServer(distros ...string) *Server {
	profiles := []shell.Profile{{Name: "PowerShell", Kind: shell.KindPwsh, Path: "pwsh.exe"}}
	for _, d := range distros {
		profiles = append(profiles, shell.Profile{Name: d, Kind: shell.KindWSL, Distro: d, Path: "wsl.exe"})
	}
	return &Server{launch: detectedLauncher(profiles, shell.Hooks{})}
}

func TestEnvironmentsOptions(t *testing.T) {
	for _, tt := range []struct {
		folder   string
		distros  []string
		selected int
	}{
		{`C:\work`, []string{"Ubuntu", "Debian"}, 0},
		{`\\wsl.localhost\ubuntu\home\u`, []string{"Ubuntu", "Debian"}, 1},
		{`//wsl$/Debian/home/u`, []string{"Ubuntu", "Debian"}, 2},
		{"/home/u", []string{"Ubuntu"}, 1},
		{"/home/u", []string{"Ubuntu", "Debian"}, 0},
		{"", []string{"Ubuntu"}, 0},
	} {
		s := environmentServer(tt.distros...)
		got := s.environments(tt.folder)
		if len(got.Options) != len(tt.distros)+1 || got.Selected != tt.selected || got.Options[0].Label != "This machine" || got.Options[0].Profile != "PowerShell" {
			t.Fatalf("environments(%q)=%+v", tt.folder, got)
		}
		for i, d := range tt.distros {
			if e := got.Options[i+1]; e.Label != "WSL "+d || e.Distro != d || e.Profile != d {
				t.Errorf("option %+v", e)
			}
		}
	}
}

func TestAttachResolvesDefaultProfileForFolder(t *testing.T) {
	s := environmentServer("Ubuntu", "Debian")
	for _, tt := range []struct{ folder, want string }{
		{`C:\work`, "PowerShell"}, {`\\wsl$\Ubuntu\home\u`, "Ubuntu"}, {"/home/u", ""}, {"", ""},
	} {
		if got := s.attachProfile("", tt.folder); got != tt.want {
			t.Errorf("attachProfile(%q)=%q want %q", tt.folder, got, tt.want)
		}
	}
	if got := s.attachProfile("Debian", `C:\work`); got != "Debian" {
		t.Fatal(got)
	}
	// A configured WSL default must not override the folder's host environment.
	s.launch = detectedLauncher([]shell.Profile{{Name: "Ubuntu", Kind: shell.KindWSL, Distro: "Ubuntu"}, {Name: "PowerShell", Kind: shell.KindPwsh}}, shell.Hooks{})
	if got := s.attachProfile("", `C:\work`); got != "PowerShell" {
		t.Fatal(got)
	}
	if got := s.attachProfile("", "/home/u"); got != "Ubuntu" {
		t.Fatal(got)
	}
	if got := folderProblem(`\\wsl$\Debian\home\u`, "Ubuntu"); !strings.Contains(got, "Debian") || !strings.Contains(got, "Ubuntu") {
		t.Fatal(got)
	}
}

func TestEnvironmentsSkipCustomCommands(t *testing.T) {
	s := &Server{launch: detectedLauncher([]shell.Profile{
		{Name: "custom", Kind: shell.KindCommand, Path: "tool"},
		{Name: "PowerShell", Kind: shell.KindPwsh, Path: "pwsh.exe"},
		{Name: "Ubuntu", Kind: shell.KindWSL, Distro: "Ubuntu", Path: "wsl.exe"},
	}, shell.Hooks{})}
	if got := s.environments(`C:\work`); len(got.Options) != 2 || got.Options[0].Profile != "PowerShell" {
		t.Fatalf("environments=%+v", got)
	}
}

func TestAttachRefusesFolderInOtherEnvironment(t *testing.T) {
	for _, tt := range []struct {
		folder string
		names  []string
	}{
		{`\\wsl.localhost\Debian\home\u`, []string{"Debian", "Ubuntu"}},
		{`C:\work`, []string{"WSL Ubuntu"}},
	} {
		s := newTestServer(t)
		s.launch.distro = func(name string) (string, bool) { return "Ubuntu", name == "Ubuntu" }
		s.launch.shell = func(name string) (shell.Profile, bool) { return shell.Profile{Name: name}, true }
		c := connect(t, s, 80, 24)
		c.Send(&api.Attach{Session: "work", Create: true, Dir: tt.folder, Profile: "Ubuntu"})
		e := nextError(t, c)
		if e.Code != api.CodeAttachFailed || len(s.Sessions()) != 0 {
			t.Fatalf("refusal %+v, sessions %+v", e, s.Sessions())
		}
		for _, name := range tt.names {
			if !strings.Contains(e.Message, name) {
				t.Errorf("refusal of %q does not name %q: %q", tt.folder, name, e.Message)
			}
		}
	}
}

func TestAttachStartsChosenProfile(t *testing.T) {
	opts := testOptions()
	base := opts.Spec
	opts.Spec = func(profile, _ string) (term.Spec, string, error) {
		spec, _, err := base(profile, "")
		return spec, profile, err
	}
	s := New(opts)
	t.Cleanup(s.Close)
	c := connect(t, s, 80, 24)
	c.Send(&api.Attach{Session: "work", Create: true, Profile: "chosen"})
	l := nextLayout(t, c, func(*api.Layout) bool { return true })
	if got := l.Windows[0].Panes[0].Profile; got != "chosen" {
		t.Fatalf("first pane profile %q", got)
	}
}

func TestNewWindowRefusesFolderInOtherEnvironment(t *testing.T) {
	s := newTestServer(t)
	s.launch.distro = func(name string) (string, bool) { return "Ubuntu", name == "Ubuntu" }
	s.launch.shell = func(name string) (shell.Profile, bool) { return shell.Profile{Name: name}, true }
	c := connect(t, s, 80, 24)
	c.Send(&api.Attach{Session: "work", Create: true})
	nextLayout(t, c, func(*api.Layout) bool { return true })
	c.Send(&api.Command{Op: api.OpNewWindow, Args: map[string]string{api.ArgProfile: "Ubuntu", api.ArgFolder: `\\wsl$\Debian\home\u`, api.ArgCheckFolder: "true"}})
	e := nextError(t, c)
	if e.Code != api.CodeCommandFailed || !strings.Contains(e.Message, "Debian") || !strings.Contains(e.Message, "Ubuntu") {
		t.Fatal(e)
	}
	s.call(func(st *state) {
		if len(st.sessions["work"].windows) != 1 {
			t.Error("refusal opened a window")
		}
	})
}

// The pane picker (prefix c, menu New terminal) sends a profile with the
// focused pane's folder and no check flag. The window must still open.
func TestNewWindowPickerOpensWSLProfileInWindowsFolder(t *testing.T) {
	s := newTestServer(t)
	s.launch.distro = func(name string) (string, bool) { return "Ubuntu", name == "Ubuntu" }
	s.launch.shell = func(name string) (shell.Profile, bool) { return shell.Profile{Name: name}, true }
	c := connect(t, s, 80, 24)
	c.Send(&api.Attach{Session: "work", Create: true})
	nextLayout(t, c, func(*api.Layout) bool { return true })
	c.Send(&api.Command{Op: api.OpNewWindow, Args: map[string]string{api.ArgProfile: "Ubuntu", api.ArgFolder: `C:\work`}})
	// The test host has no C:\work, so the pane start adds a notice. Skip it:
	// only a refusal or a missing window fails this test.
	deadline := time.Now().Add(apitest.Wait)
	for time.Now().Before(deadline) {
		m, _ := c.Next(time.Second)
		if e, ok := m.(*api.Error); ok && e.Code != api.CodeNotice {
			t.Fatalf("picker refused: %v", e)
		}
		if l, ok := m.(*api.Layout); ok && len(l.Windows) == 2 {
			return
		}
	}
	t.Fatal("picker window did not open")
}

func TestAttachDefaultEnvironmentReachesFirstPane(t *testing.T) {
	for _, tt := range []struct {
		folder  string
		distros []string
		want    string
	}{
		{`C:\work`, []string{"Ubuntu", "Debian"}, "PowerShell"},
		{`\\wsl$\Debian\home\u`, []string{"Ubuntu", "Debian"}, "Debian"},
		{"/home/u", []string{"Ubuntu"}, "Ubuntu"},
		{"/home/u", []string{"Ubuntu", "Debian"}, "configured"},
	} {
		opts := testOptions()
		base := opts.Spec
		opts.Spec = func(profile, _ string) (term.Spec, string, error) {
			spec, _, err := base(profile, "")
			if profile == "" {
				profile = "configured"
			}
			return spec, profile, err
		}
		s := New(opts)
		t.Cleanup(s.Close)
		detected := environmentServer(tt.distros...).launch
		detected.spec = s.launch.spec
		s.launch = detected
		c := connect(t, s, 80, 24)
		c.Send(&api.Attach{Session: "work", Create: true, Dir: tt.folder})
		l := nextLayout(t, c, func(*api.Layout) bool { return true })
		if got := l.Windows[0].Panes[0].Profile; got != tt.want {
			t.Fatalf("folder %q first profile %q, want %q", tt.folder, got, tt.want)
		}
	}
}

func TestEnvironmentListReply(t *testing.T) {
	s := newTestServer(t)
	profiles := environmentServer("Ubuntu").launch
	profiles.spec = s.launch.spec
	s.launch = profiles
	c := connect(t, s, 80, 24)
	c.Send(&api.EnvironmentListRequest{RequestID: "environment", Folder: `\\wsl$\Ubuntu\home\u`})
	list, problem := apitest.Reply[*api.EnvironmentList](c)
	if problem != nil || list.RequestID != "environment" || list.Selected != 1 {
		t.Fatalf("reply %+v, problem %+v", list, problem)
	}
}
