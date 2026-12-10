package api

import (
	"errors"
	"strings"
	"testing"
)

func TestSessionRequestsValidate(t *testing.T) {
	tests := []struct {
		name string
		v    interface{ Validate() error }
		ok   bool
	}{
		{"kill", &KillSession{Session: "api"}, true},
		{"kill with no session", &KillSession{}, false},
		{"rename", &RenameSession{Session: "api", Name: "web app"}, true},
		{"rename to the longest name", &RenameSession{Session: "api", Name: strings.Repeat("a", MaxSessionName)}, true},
		{"rename with no session", &RenameSession{Name: "web"}, false},
		{"rename to nothing", &RenameSession{Session: "api"}, false},
		{"rename to a long name", &RenameSession{Session: "api", Name: strings.Repeat("a", MaxSessionName+1)}, false},
		{"rename with spaces around", &RenameSession{Session: "api", Name: " web"}, false},
		{"rename with a control character", &RenameSession{Session: "api", Name: "we\tb"}, false},
		{"rename to bad UTF-8", &RenameSession{Session: "api", Name: "\xff"}, false},
		{"rename with slash", &RenameSession{Session: "api", Name: "x/y"}, false},
		{"rename with backslash", &RenameSession{Session: "api", Name: `a\b`}, false},
		{"rename with leading dash", &RenameSession{Session: "api", Name: "-x"}, false},
		{"rename to command", &RenameSession{Session: "api", Name: "help"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.v.Validate()
			if (err == nil) != tt.ok {
				t.Fatalf("Validate() = %v, want ok=%v", err, tt.ok)
			}
			if err != nil && !errors.Is(err, ErrInvalidSessionRequest) {
				t.Fatalf("error %v does not wrap ErrInvalidSessionRequest", err)
			}
		})
	}
}

func TestAttachValidate(t *testing.T) {
	tests := []struct {
		name string
		a    Attach
		ok   bool
	}{
		{"named", Attach{Session: "api"}, true},
		{"legacy name with slash", Attach{Session: "x/y"}, true},
		{"numbered", Attach{Create: true}, true},
		{"escape sequence", Attach{Session: "x\x1b[2J", Create: true}, false},
		{"too long", Attach{Session: strings.Repeat("a", MaxSessionName+1), Create: true}, false},
		{"with a pane", Attach{Session: "api", Pane: 3}, true},
		{"negative pane", Attach{Session: "api", Pane: -1}, false},
		{"first shell", Attach{Create: true, FirstKind: PaneTerminal, SkipProjectLayout: true}, true},
		{"first chat", Attach{Create: true, FirstKind: PaneChat}, true},
		{"first side pane", Attach{Create: true, FirstKind: PaneViewer}, false},
	}
	for _, tt := range tests {
		err := tt.a.Validate()
		if (err == nil) != tt.ok || (err != nil && !errors.Is(err, ErrInvalidSessionRequest)) {
			t.Errorf("%s: Validate() = %v, want ok=%v", tt.name, err, tt.ok)
		}
	}
}

func TestValidNewSessionName(t *testing.T) {
	names := []string{"x/y", `a\b`, "-x", "", strings.Repeat("a", MaxSessionName+1), " web", "we\tb", "\xff"}
	names = append(names, ReservedSessionNames[:]...)
	for _, name := range names {
		if err := ValidNewSessionName(name); !errors.Is(err, ErrInvalidSessionRequest) {
			t.Errorf("ValidNewSessionName(%q) = %v, want invalid session request", name, err)
		}
	}
	if err := ValidNewSessionName("web app"); err != nil {
		t.Errorf("ValidNewSessionName(web app) = %v", err)
	}
}

// TestShutdownTypeNeverChanges: servers of every later version accept
// Shutdown by this number after a mismatched handshake; it must not move.
func TestShutdownTypeNeverChanges(t *testing.T) {
	if TypeShutdown != 21 {
		t.Fatalf("TypeShutdown = %d, want 21 forever", TypeShutdown)
	}
}
