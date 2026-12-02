package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
)

// writeConfig writes body to a config file in a fresh temp folder and
// returns its path.
func writeConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestDefaultsWhenMissing(t *testing.T) {
	dir := t.TempDir()
	for _, path := range []string{
		filepath.Join(dir, "config.toml"),
		filepath.Join(dir, "no-such-folder", "config.toml"),
	} {
		got, err := Load(path)
		if err != nil {
			t.Fatalf("Load(%q) error = %v, want nil", path, err)
		}
		if got.Theme.Background != BackgroundTheme {
			t.Errorf("missing file background = %q, want %q", got.Theme.Background, BackgroundTheme)
		}
		if !reflect.DeepEqual(got, Defaults()) {
			t.Errorf("Load(%q) = %+v, want Defaults() %+v", path, got, Defaults())
		}
	}
}

func TestDefaults(t *testing.T) {
	d := Defaults()
	if d.Keys.Prefix != "C-b" {
		t.Errorf("Keys.Prefix = %q, want %q", d.Keys.Prefix, "C-b")
	}
	if d.Scrollback.Lines != 2000 {
		t.Errorf("Scrollback.Lines = %d, want 2000", d.Scrollback.Lines)
	}
	if d.Theme.Name != "default" {
		t.Errorf("Theme.Name = %q, want %q", d.Theme.Name, "default")
	}
	if d.Theme.Background != BackgroundTheme {
		t.Errorf("Theme.Background = %q, want %q", d.Theme.Background, BackgroundTheme)
	}
	if !d.Sessions.Save || d.Sessions.Lines != 2000 {
		t.Errorf("Sessions = %+v, want saving on with 2000 lines", d.Sessions)
	}
	if !d.Notify.NeedsYou || !d.Notify.TurnEnd {
		t.Errorf("Notify = %+v, want both events on", d.Notify)
	}
	if err := d.validate(); err != nil {
		t.Errorf("Defaults().validate() = %v, want nil", err)
	}
}

func TestOverrides(t *testing.T) {
	tests := []struct {
		name string
		body string
		want func(*Config)
	}{
		{
			name: "prefix and scrollback",
			body: "[keys]\nprefix = \"C-a\"\n\n[scrollback]\nlines = 5000\n",
			want: func(c *Config) {
				c.Keys.Prefix = "C-a"
				c.Scrollback.Lines = 5000
			},
		},
		{
			name: "empty file keeps defaults",
			body: "",
			want: func(*Config) {},
		},
		{
			name: "comments only keep defaults",
			body: "# nothing here\n",
			want: func(*Config) {},
		},
		{
			name: "every field",
			body: `[keys]
prefix = "C-a"

[keys.bind]
"|" = "split-right"
"-" = "split-down"
"%" = "none"

[scrollback]
lines = 10000

[profile]
default = "Ubuntu"

[theme]
name = "light"
background = "terminal"
`,
			want: func(c *Config) {
				c.Keys.Prefix = "C-a"
				c.Keys.Bind = map[string]string{"|": "split-right", "-": "split-down", "%": "none"}
				c.Scrollback.Lines = 10000
				c.Profile.Default = "Ubuntu"
				c.Theme.Name = "light"
				c.Theme.Background = BackgroundTerminal
			},
		},
		{
			name: "saving off",
			body: "[sessions]\nsave = false\n",
			want: func(c *Config) { c.Sessions.Save = false },
		},
		{
			name: "layout and folders only",
			body: "[sessions]\nlines = 0\n",
			want: func(c *Config) { c.Sessions.Lines = 0 },
		},
		{
			name: "several keys for one action",
			body: "[keys.bind]\n\"|\" = \"split-right\"\n\".\" = \"split-right\"\n\"C-Left\" = \"focus-left\"\n",
			want: func(c *Config) {
				c.Keys.Bind = map[string]string{"|": "split-right", ".": "split-right", "C-Left": "focus-left"}
			},
		},
		{
			name: "dotted keys and inline table",
			body: "keys.prefix = \"C-a\"\ntheme = { name = \"light\" }\n",
			want: func(c *Config) {
				c.Keys.Prefix = "C-a"
				c.Theme.Name = "light"
			},
		},
		{
			name: "notifications off by event",
			body: "[notify]\nneeds_you = false\n",
			want: func(c *Config) { c.Notify.NeedsYou = false },
		},
		{
			name: "notifications off",
			body: "[notify]\nneeds_you = false\nturn_end = false\n",
			want: func(c *Config) { c.Notify = Notify{} },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Load(writeConfig(t, tt.body))
			if err != nil {
				t.Fatalf("Load error = %v, want nil", err)
			}
			want := Defaults()
			tt.want(&want)
			if !reflect.DeepEqual(got, want) {
				t.Errorf("Load = %+v, want %+v", got, want)
			}
		})
	}
}

func TestInvalidKeyReportsLine(t *testing.T) {
	tests := []struct {
		name     string
		body     string
		wantLine int
		wantKey  string
		wantText []string // substrings the message must hold
	}{
		{
			name:     "syntax error",
			body:     "[keys]\nprefix = \"C-a\"\nbroken =\n",
			wantLine: 3,
			wantText: []string{"line 3"},
		},
		{
			name:     "unknown key",
			body:     "[keys]\nprefix = \"C-a\"\nprefx = \"C-b\"\n",
			wantLine: 3,
			wantKey:  "keys.prefx",
			wantText: []string{"line 3", `"keys.prefx"`, "unknown key"},
		},
		{
			name:     "unknown table",
			body:     "[scrollback]\nlines = 10\n\n[colour]\nname = \"x\"\n",
			wantLine: 4,
			wantKey:  "colour",
			wantText: []string{"line 4", `"colour"`, "unknown key"},
		},
		{
			name:     "unknown top-level key",
			body:     "# my config\nfont = \"mono\"\n",
			wantLine: 2,
			wantKey:  "font",
			wantText: []string{"line 2", `"font"`},
		},
		{
			name:     "unknown key in inline table points at the table",
			body:     "\nkeys = { prefix = \"C-a\", bogus = 1 }\n",
			wantLine: 2,
			wantKey:  "keys.bogus",
			wantText: []string{"line 2", `"keys.bogus"`},
		},
		{
			name:     "wrong type",
			body:     "[scrollback]\n\nlines = \"many\"\n",
			wantText: []string{"line 3", "scrollback.lines"},
		},
		{
			name:     "negative scrollback",
			body:     "[scrollback]\nlines = -5\n",
			wantLine: 2,
			wantKey:  "scrollback.lines",
			wantText: []string{"line 2", `"scrollback.lines"`, "at least 1"},
		},
		{
			name:     "zero scrollback",
			body:     "[scrollback]\nlines = 0\n",
			wantLine: 2,
			wantKey:  "scrollback.lines",
		},
		{
			name:     "empty prefix",
			body:     "[theme]\nname = \"light\"\n[keys]\nprefix = \"\"\n",
			wantLine: 4,
			wantKey:  "keys.prefix",
			wantText: []string{"line 4", `"keys.prefix"`},
		},
		{
			name:     "empty action",
			body:     "[keys.bind]\n\"|\" = \"split-right\"\n\".\" = \"\"\n",
			wantLine: 3,
			wantKey:  "keys.bind.\".\"",
			wantText: []string{"line 3", "use \"none\" to unbind"},
		},
		{
			name:     "empty key",
			body:     "[keys.bind]\n\"\" = \"split-right\"\n",
			wantLine: 2,
			wantText: []string{"line 2", "the key must not be empty"},
		},
		{
			name:     "bind value of the wrong type",
			body:     "[keys.bind]\n\"|\" = 5\n",
			wantText: []string{"line 2"},
		},
		{
			name:     "empty theme",
			body:     "[theme]\nname = \"\"\n",
			wantLine: 2,
			wantKey:  "theme.name",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := writeConfig(t, tt.body)
			got, err := Load(path)
			if err == nil {
				t.Fatalf("Load error = nil, want an error; got %+v", got)
			}
			var ce *Error
			if !errors.As(err, &ce) {
				t.Fatalf("Load error %v (%T) is not a *Error", err, err)
			}
			if ce.Path != path {
				t.Errorf("Path = %q, want %q", ce.Path, path)
			}
			if tt.wantLine != 0 && ce.Line != tt.wantLine {
				t.Errorf("Line = %d, want %d (%v)", ce.Line, tt.wantLine, err)
			}
			if tt.wantKey != "" && ce.Key != tt.wantKey {
				t.Errorf("Key = %q, want %q (%v)", ce.Key, tt.wantKey, err)
			}
			msg := err.Error()
			for _, s := range append(tt.wantText, path) {
				if !strings.Contains(msg, s) {
					t.Errorf("message %q does not contain %q", msg, s)
				}
			}
		})
	}
}

func TestMalformedTableHeaderReportsLine(t *testing.T) {
	tests := []struct {
		name string
		body string
		line int
	}{
		{"first line", "[keys\nprefix = \"C-b\"\n", 1},
		{"second line", "x = 1\n[scrollback\nlines = 3\n", 2},
		{"trailing newline", "[keys\n", 1},
		{"trailing dot", "x = 1\n[a.\ny = 2\n", 2},
		{"array of tables", "x = 1\n[[keys]\nprefix = \"C-b\"\n", 2},
		{"CRLF", "x = 1\r\n[scrollback\r\nlines = 3\r\n", 2},
		{"end of file", "x = 1\n[scrollback", 2},
		{"unexpected character", "x = 1\n[scrollback!\n", 2},
		{"missing key value", "[keys]\nprefix =\n", 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := writeConfig(t, tt.body)
			_, err := Load(path)
			var ce *Error
			if !errors.As(err, &ce) {
				t.Fatalf("Load error = %v, want *config.Error", err)
			}
			if ce.Path != path || ce.Line != tt.line {
				t.Errorf("file %q, line %d; want %q, line %d", ce.Path, ce.Line, path, tt.line)
			}
			prefix := fmt.Sprintf("%s: line %d:", path, tt.line)
			if !strings.HasPrefix(err.Error(), prefix) {
				t.Errorf("Load error = %q, want prefix %q", err, prefix)
			}
			var pe toml.ParseError
			if !errors.As(err, &pe) {
				t.Fatalf("Load error = %v, want wrapped toml.ParseError", err)
			}
		})
	}
}

func TestUnreadableFile(t *testing.T) {
	// A folder where the file should be cannot be read as a file.
	path := t.TempDir()
	_, err := Load(path)
	var ce *Error
	if !errors.As(err, &ce) {
		t.Fatalf("Load(folder) error = %v, want a *Error", err)
	}
	if ce.Err == nil {
		t.Errorf("Err = nil, want the read error")
	}
}

func TestDefaultPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // os.UserHomeDir reads this on Windows
	got, err := DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(home, ".snow", "config.toml")
	if got != want {
		t.Errorf("DefaultPath() = %q, want %q", got, want)
	}
}

func TestDefaultsAreIndependent(t *testing.T) {
	a := Defaults()
	a.Keys.Bind = map[string]string{"x": "y"}
	if b := Defaults(); b.Keys.Bind != nil {
		t.Errorf("Defaults() shares state between calls: Bind = %v", b.Keys.Bind)
	}
}

func TestLocateNamesTheLine(t *testing.T) {
	path := writeConfig(t, "[keys]\nprefix = \"C-a\"\n\n[keys.bind]\n\"|\" = \"split-right\"\n\".\" = \"nope\"\n")
	cause := errors.New("unknown action \"nope\"")
	err := Locate(path, []string{"keys", "bind", "."}, cause.Error(), cause)
	var ce *Error
	if !errors.As(err, &ce) {
		t.Fatalf("Locate = %v, want a *Error", err)
	}
	if ce.Path != path || ce.Line != 6 || ce.Key != `keys.bind."."` {
		t.Errorf("Path %q, Line %d, Key %q; want the file, line 6, and the key", ce.Path, ce.Line, ce.Key)
	}
	if !errors.Is(err, cause) {
		t.Error("the cause is lost")
	}
	if msg := err.Error(); !strings.Contains(msg, "line 6") || !strings.Contains(msg, path) {
		t.Errorf("message %q lacks the file or line", msg)
	}
}

func TestLocateWithUnreadableFileStillNamesTheKey(t *testing.T) {
	err := Locate(filepath.Join(t.TempDir(), "gone.toml"), []string{"keys", "prefix"}, "bad", nil)
	var ce *Error
	if !errors.As(err, &ce) || ce.Line != 0 || ce.Key != "keys.prefix" {
		t.Fatalf("Locate = %+v, want line 0 and the key", err)
	}
}

func TestSessionLinesBounds(t *testing.T) {
	for body, ok := range map[string]bool{
		"[sessions]\nlines = 2000\n": true,
		"[sessions]\nlines = 2001\n": false,
		"[sessions]\nlines = -1\n":   false,
	} {
		_, err := Load(writeConfig(t, body))
		if (err == nil) != ok {
			t.Errorf("%q: Load error = %v, want ok=%v", body, err, ok)
		}
	}
}

// TestChatModel: the chat model must have the provider/model form; empty
// keeps the default.
func TestChatModel(t *testing.T) {
	for body, ok := range map[string]bool{
		"[chat]\nmodel = \"anthropic/claude-sonnet-5-5\"\neffort = \"high\"\n": true,
		"[chat]\nmodel = \"\"\n":                  true,
		"[chat]\nmodel = \"claude-sonnet-5-5\"\n": false,
		"[chat]\nmodel = \"anthropic/\"\n":        false,
	} {
		cfg, err := Load(writeConfig(t, body))
		if (err == nil) != ok {
			t.Errorf("%q: Load error = %v, want ok=%v", body, err, ok)
		}
		if err == nil && strings.Contains(body, "high") && (cfg.Chat.Model != "anthropic/claude-sonnet-5-5" || cfg.Chat.Effort != "high") {
			t.Errorf("chat %+v", cfg.Chat)
		}
	}
}

// TestConfigHidesGaugeAndCost: the gauge and cost show unless
// [chat] usage is false.
func TestConfigHidesGaugeAndCost(t *testing.T) {
	if !Defaults().Chat.Usage {
		t.Fatal("usage hidden by default")
	}
	for body, want := range map[string]bool{
		"[chat]\nmodel = \"anthropic/claude-sonnet-5-5\"\n": true,
		"[chat]\nusage = false\n":                           false,
		"[chat]\nusage = true\n":                            true,
	} {
		cfg, err := Load(writeConfig(t, body))
		if err != nil || cfg.Chat.Usage != want {
			t.Errorf("%q: usage %v, err %v; want %v", body, cfg.Chat.Usage, err, want)
		}
	}
}

func TestThemeBackgroundValues(t *testing.T) {
	for _, tt := range []struct {
		value string
		valid bool
	}{
		{BackgroundTheme, true},
		{BackgroundTerminal, true},
		{"paint", false},
		{"", false},
		{"Theme", false},
	} {
		t.Run(tt.value, func(t *testing.T) {
			cfg, err := Load(writeConfig(t, "[theme]\nbackground = \""+tt.value+"\"\n"))
			if tt.valid {
				if err != nil || cfg.Theme.Background != tt.value {
					t.Fatalf("Load background = %q, %v; want %q", cfg.Theme.Background, err, tt.value)
				}
				return
			}
			var cfgErr *Error
			if !errors.As(err, &cfgErr) || cfgErr.Key != "theme.background" {
				t.Fatalf("Load error = %v, want theme.background error", err)
			}
		})
	}
}

func TestDescribeTypeMismatchDecoderAliases(t *testing.T) {
	tests := []struct {
		name string
		want string
	}{
		{"float", "expected a decimal number, found text"},
		{"map", "expected a table, found text"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msg := "incompatible types: TOML value has type string; destination has type " + tt.name
			if got := describeTypeMismatch(msg); got != tt.want {
				t.Errorf("describeTypeMismatch(%q) = %q, want %q", msg, got, tt.want)
			}
		})
	}
}

func TestConfigTypeErrorsUsePlainLanguage(t *testing.T) {
	tests := []struct {
		name string
		body string
		key  string
		msg  string
	}{
		{"number instead of text", "[keys]\nprefix = 5\n", "keys.prefix", "expected text, found a number"},
		{"text instead of integer", "[scrollback]\nlines = \"many\"\n", "scrollback.lines", "expected a whole number, found text"},
		{"decimal instead of integer", "[scrollback]\nlines = 2.5\n", "scrollback.lines", "expected a whole number, found a decimal number"},
		{"text instead of boolean", "[sessions]\nsave = \"yes\"\n", "sessions.save", "expected a true or false value, found text"},
		{"date instead of text", "[keys]\nprefix = 2026-11-30\n", "keys.prefix", "expected text, found a date or time"},
		{"list instead of text", "[keys]\nprefix = [\"C-b\"]\n", "keys.prefix", "expected text, found a list"},
		{"text instead of list", "[provider.example]\nmodels = \"one\"\n", "provider.example.models", "expected a list, found text"},
		{"list item", "[provider.example]\nmodels = [\"one\", 5]\n", "provider.example.models", "expected text, found a number"},
		{"table instead of text", "[keys]\nprefix = { key = \"C-b\" }\n", "keys.prefix", "expected text, found a table"},
		{"number instead of provider table", "[provider]\nexample = 5\n", "provider.example", "expected a table, found a number"},
		{"number instead of settings group", "# config\nkeys = 5\n", "keys", "expected a table, found a number"},
		{"table array instead of settings group", "# config\n[[keys]]\n", "keys", "expected a table, found a list of tables"},
		{"quoted binding", "[keys.bind]\n\"|\" = false\n", `keys.bind."|"`, "expected text, found a true or false value"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := writeConfig(t, tt.body)
			_, err := Load(path)
			var ce *Error
			if !errors.As(err, &ce) {
				t.Fatalf("Load error = %v, want *config.Error", err)
			}
			want := fmt.Sprintf("%s: line 2: key %q: %s", path, tt.key, tt.msg)
			if err.Error() != want {
				t.Errorf("Load error = %q, want %q", err, want)
			}
			if ce.Path != path || ce.Line != 2 || ce.Key != tt.key {
				t.Errorf("file %q, line %d, key %q; want %q, line 2, key %q", ce.Path, ce.Line, ce.Key, path, tt.key)
			}
			if errors.Unwrap(err) == nil {
				t.Error("Load error has no wrapped decoder error")
			}
		})
	}

	t.Run("missing line", func(t *testing.T) {
		cause := errors.New(`toml: (last key "keys.prefix"): incompatible types: TOML value has type int64; destination has type string`)
		got := typeError(cause)
		if got.Line != 0 || got.Key != "keys.prefix" || got.Msg != "expected text, found a number" {
			t.Errorf("typeError returned line %d, key %q, and message %q", got.Line, got.Key, got.Msg)
		}
		if !errors.Is(got, cause) {
			t.Error("typeError did not wrap the cause")
		}
	})

	t.Run("unrecognized mismatch", func(t *testing.T) {
		const detail = "incompatible types: TOML value has type custom.value; destination has type string"
		cause := errors.New(`toml: line 2 (last key "keys.prefix"): ` + detail)
		got := typeError(cause)
		if got.Line != 2 || got.Key != "keys.prefix" || got.Msg != detail {
			t.Errorf("typeError returned line %d, key %q, and message %q", got.Line, got.Key, got.Msg)
		}
		if !errors.Is(got, cause) {
			t.Error("typeError did not wrap the cause")
		}
	})
}
