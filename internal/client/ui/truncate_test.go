package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestTruncateMiddle(t *testing.T) {
	tests := []struct {
		name, text string
		width      int
		want       string
	}{
		{"fits", "short", 8, "short"},
		{"cut", "0123456789", 6, "01…789"},
		{"wide rune", "界abcdef", 6, "界…def"},
		{"zero", "text", 0, ""},
		{"one", "text", 1, "…"},
		{"two", "text", 2, "t…"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := TruncateMiddle(tt.text, tt.width)
			if got != tt.want {
				t.Fatalf("TruncateMiddle(%q, %d) = %q, want %q", tt.text, tt.width, got, tt.want)
			}
			if gotWidth := ansi.StringWidth(got); gotWidth > tt.width {
				t.Fatalf("result width = %d, want at most %d", gotWidth, tt.width)
			}
		})
	}
	styled := "\x1b[31m1234567890\x1b[0m"
	got := TruncateMiddle(styled, 6)
	if ansi.StringWidth(got) > 6 || !strings.Contains(ansi.Strip(got), "…") {
		t.Fatalf("styled result %q is not a width-safe middle cut", got)
	}
}
