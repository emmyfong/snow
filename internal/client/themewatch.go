package client

import (
	"fmt"
	"os"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/internal/config"
)

// themeCheckEvery is how often a client looks at its config file for a new
// theme, so a theme picked in one Snow window reaches the others.
const themeCheckEvery = 2 * time.Second

// configCheckedMsg is the result of one look at the config file: its time
// of change, the background preference and the theme when valid.
type configCheckedMsg struct {
	th         *theme.Theme
	mod        time.Time
	background string
	err        error
}

// themed is a screen that can change its theme while it is open.
type themed interface{ SetTheme(theme.Theme) }

// watchTheme looks at the config file at path after themeCheckEvery. The
// look runs off the model's goroutine, as a tea.Tick does.
func watchTheme(path string, last time.Time) tea.Cmd {
	return tea.Tick(themeCheckEvery, func(time.Time) tea.Msg { return checkTheme(path, last) })
}

// checkTheme reads the theme from the config file at path if the file
// changed after last. A missing, unreadable, or wrong file names no theme:
// the screen keeps what it has, and the next start reports the problem.
func checkTheme(path string, last time.Time) configCheckedMsg {
	fi, err := os.Stat(path)
	if os.IsNotExist(err) {
		return configCheckedMsg{mod: last}
	}
	if err != nil {
		return configCheckedMsg{mod: last, err: fmt.Errorf("read config file: %w", err)}
	}
	if !fi.ModTime().After(last) {
		return configCheckedMsg{mod: last}
	}
	res := configCheckedMsg{mod: fi.ModTime()}
	cfg, err := config.Load(path)
	if err != nil {
		res.err = fmt.Errorf("read config file: %w", err)
		return res
	}
	res.background = cfg.Theme.Background
	if th, err := theme.Named(cfg.Theme.Name); err == nil {
		res.th = &th
	} else {
		res.err = fmt.Errorf("load theme %q: %w", cfg.Theme.Name, err)
	}
	return res
}

// applyTheme makes th the app's theme and updates each open screen.
func (a *app) applyTheme(th theme.Theme) {
	a.theme = th
	a.configTheme = th
	for _, screen := range []Screen{a.screen, a.back} {
		if screen == nil {
			continue
		}
		a.setScreenBackground(screen)
		if s, ok := screen.(themed); ok {
			s.SetTheme(th)
		}
	}
	if current, ok := a.screen.(interface{ CurrentTheme() theme.Theme }); ok {
		a.theme = current.CurrentTheme()
	}
	for _, screen := range []Screen{a.screen, a.back} {
		if screen != nil {
			a.setScreenBackground(screen)
		}
	}
}

// previewTheme applies a temporary theme without changing screen restore points.
func (a *app) previewTheme(th theme.Theme) {
	a.theme = th
	for _, screen := range []Screen{a.screen, a.back} {
		if screen == nil {
			continue
		}
		a.setScreenBackground(screen)
		if s, ok := screen.(interface{ SetPreviewTheme(theme.Theme) }); ok {
			s.SetPreviewTheme(th)
		} else if s, ok := screen.(themed); ok {
			s.SetTheme(th)
		}
	}
}
