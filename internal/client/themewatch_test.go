package client

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/emmyfong/snow/internal/client/home"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/pkg/api"
)

// TestCheckThemeSeesAChangedFile: another Snow window saved a theme, or the
// user edited the file; the check reports the new theme once.
func TestCheckThemeSeesAChangedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if got := checkTheme(path, time.Time{}); got.th != nil {
		t.Fatalf("no file: got theme %v, want none", got.th.Name)
	}
	if err := os.WriteFile(path, []byte("[theme]\nname = \"Nord\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got := checkTheme(path, time.Time{})
	if got.th == nil || got.th.Name != "Nord" {
		t.Fatalf("got %+v, want Nord", got)
	}
	if again := checkTheme(path, got.mod); again.th != nil {
		t.Fatal("an unchanged file reported a theme again")
	}
	if err := os.WriteFile(path, []byte("[theme]\nname = \"neon\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(time.Hour)
	if err := os.Chtimes(path, future, future); err != nil {
		t.Fatal(err)
	}
	if bad := checkTheme(path, got.mod); bad.th != nil {
		t.Fatal("an unknown theme name was applied")
	} else if bad.err == nil || !strings.Contains(bad.err.Error(), "neon") {
		t.Fatalf("unknown theme error = %v, want the theme name", bad.err)
	}
}

func TestCheckThemeReturnsMalformedConfigError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("[theme\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(time.Hour)
	if err := os.Chtimes(path, future, future); err != nil {
		t.Fatal(err)
	}
	got := checkTheme(path, time.Time{})
	if got.err == nil || !strings.Contains(got.err.Error(), "config") {
		t.Fatalf("error = %v, want config parse error", got.err)
	}
}

// TestConfigThemeReachesTheScreen: the app applies a theme from the file to
// the screen on show and to screens it opens later.
func TestConfigThemeReachesTheScreen(t *testing.T) {
	a := newHomeApp(func(api.Message) {}, "v0.1.0", "", theme.Default())
	nord, _ := theme.ByName("Nord")
	a.Update(configCheckedMsg{th: &nord, mod: time.Now()})
	if a.theme.Name != "Nord" {
		t.Fatalf("app theme %q, want Nord", a.theme.Name)
	}
	if h, ok := a.screen.(*home.Model); !ok || h.Theme().Name != "Nord" {
		t.Fatal("the home page did not switch to Nord")
	}
}

func TestConfigThemeErrorReachesHome(t *testing.T) {
	a := newHomeApp(func(api.Message) {}, "v0.1.0", "", theme.Default())
	a.screen.(*home.Model).SetSize(80, 24)
	a.Update(configCheckedMsg{err: errors.New("load theme: unknown theme neon")})
	if view := a.screen.View().Content; !strings.Contains(view, "Could not apply the changed config theme") {
		t.Fatalf("theme watcher error did not reach home:\n%s", view)
	}
}

func TestSessionThemeWatchContinuesAfterInvalidConfig(t *testing.T) {
	a := newHomeApp(func(api.Message) {}, "v0.1.0", "", theme.Default())
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	openSession(t, a, "api")
	a.configPath = filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(a.configPath, []byte("[theme]\nname = \"Nord\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, cmd := a.Update(configCheckedMsg{err: errors.New("unknown theme neon")})
	if !strings.Contains(a.View().Content, "neon") || a.theme.Name != theme.Default().Name {
		t.Fatal("session did not show the error with its original theme")
	}
	batch, ok := cmd().(tea.BatchMsg)
	if !ok {
		t.Fatal("session did not schedule the next theme check alongside the notice timer")
	}
	for _, next := range batch {
		if checked, ok := next().(configCheckedMsg); ok {
			a.Update(checked)
			if a.theme.Name != "Nord" {
				t.Fatalf("corrected theme = %s, want Nord", a.theme.Name)
			}
			return
		}
	}
	t.Fatal("no theme check ran after the error")
}
