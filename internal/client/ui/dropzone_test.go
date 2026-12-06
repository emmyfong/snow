package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"github.com/emmyfong/snow/internal/client/theme"
)

func TestDropZoneFitsItsBox(t *testing.T) {
	for _, th := range []theme.Theme{theme.Default(), theme.Default().For(colorprofile.ASCII)} {
		box := DropZone(th, DropZoneOptions{Width: 10, Height: 3, Label: "Left of wide 漢字 pane"})
		lines := strings.Split(ansi.Strip(box), "\n")
		if len(lines) != 3 {
			t.Fatalf("drop preview has %d rows, want 3", len(lines))
		}
		for _, line := range lines {
			if ansi.StringWidth(line) != 10 {
				t.Errorf("wrong row width: %q", line)
			}
		}
		if strings.Contains(lines[1], "wide") || !strings.Contains(lines[1], "Left of") {
			t.Errorf("label did not fit: %q", lines[1])
		}
		if th.DropZone == nil && (!strings.HasPrefix(lines[0], th.Glyphs.TopLeft) || !strings.HasSuffix(lines[2], th.Glyphs.BottomRight)) {
			t.Errorf("no-color preview is missing its outline: %q", lines)
		}
		if got := DropZone(th, DropZoneOptions{Width: 10}); got != "" {
			t.Errorf("empty preview: %q", got)
		}
	}
}
