package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/emmyfong/snow/internal/client/theme"
)

func TestListClip(t *testing.T) {
	for _, width := range []int{0, 1, 2, 8, 20, 40} {
		for _, tail := range []string{"", "…"} {
			out := ansi.Strip(List(theme.Default(), ListOptions{
				Items: []ListItem{{Cols: []string{"chat", "Open a chat with 界 beside this pane"}}},
				Width: width, Clip: tail,
			}))
			if got := ansi.StringWidth(out); got > width {
				t.Fatalf("width %d: got %d cells: %q", width, got, out)
			}
			if width > 0 && tail != "" && !strings.HasSuffix(strings.TrimSpace(out), tail) {
				t.Fatalf("width %d: no clipping tail: %q", width, out)
			}
		}
	}
}
