package config

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestConfigRequiresTablesForMapSettings(t *testing.T) {
	tests := []struct {
		key, body, reason string
		line              int
	}{
		{"keys.bind", "[keys]\nbind = 5\n", "a number", 2},
		{"provider", "provider = 5\n", "a number", 1},
		{"agent", "agent = 5\n", "a number", 1},
		{"role", "role = false\n", "a true or false value", 1},
		{"agent.example.env", "[agent.example]\ncommand = [\"bash\"]\nenv = []\n", "a list", 3},
	}
	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.toml")
			if err := os.WriteFile(path, []byte(tt.body), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := Load(path)
			var failure *Error
			if !errors.As(err, &failure) || failure.Path != path || failure.Key != tt.key ||
				failure.Line != tt.line || failure.Msg != "expected a table, found "+tt.reason {
				t.Fatalf("Load error = %v", err)
			}
		})
	}
}

func TestConfigAcceptsMapTables(t *testing.T) {
	const input = "role = {}\n[keys.bind]\nx = \"split-right\"\n[agent.example]\ncommand = [\"bash\"]\nenv = { EXAMPLE = \"value\" }\n"
	cfg, err := parse(input)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Keys.Bind["x"] != "split-right" || cfg.Agents["example"].Env["EXAMPLE"] != "value" {
		t.Fatalf("accepted tables lost their values: %+v", cfg)
	}
}
