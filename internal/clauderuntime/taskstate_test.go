package clauderuntime

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/emmyfong/snow/internal/convstore"
)

func TestTaskIntentCutsOnRuneBoundaries(t *testing.T) {
	tests := []struct {
		name, text string
		want       int
		valid      bool // the cut keeps valid UTF-8
	}{
		{"short text is kept", "hello", len("hello"), true},
		{"long multibyte text keeps whole characters", strings.Repeat("é", convstore.MaxTaskIntent), convstore.MaxTaskIntent, true},
		{"invalid byte at the start does not empty the intent", "\xff" + strings.Repeat("a", 2*convstore.MaxTaskIntent), convstore.MaxTaskIntent, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := taskIntent(tt.text)
			if len(got) != tt.want {
				t.Fatalf("len(taskIntent) = %d, want %d", len(got), tt.want)
			}
			if tt.valid && !utf8.ValidString(got) {
				t.Fatal("taskIntent split a character")
			}
		})
	}
}
