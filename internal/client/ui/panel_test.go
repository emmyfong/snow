package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/emmyfong/snow/internal/client/theme"
)

// TestChoiceBoxTopEdgeStyle checks terminal cells after the title's style reset.
func TestChoiceBoxTopEdgeStyle(t *testing.T) {
	th := theme.Default()
	for _, alert := range []bool{false, true} {
		for _, title := range []string{"", "Allow write?", "界界界 choice"} {
			for _, width := range []int{4, 5, 9, 24, 80, 120} {
				t.Run(fmt.Sprintf("alert=%t/%s/%d", alert, title, width), func(t *testing.T) {
					o := ChoiceOptions{Width: width, Title: title, Alert: alert}
					out := ChoiceBox(th, o)
					for _, row := range strings.Split(out, "\n") {
						if got := ansi.StringWidth(row); got != width {
							t.Fatalf("row width %d, want %d: %q", got, width, row)
						}
					}
					fg, edge := boxColors(th, o)
					scr := cellsOf(out, width, 2)
					for x := range width {
						c := scr.CellAt(x, 0)
						if c.Content != th.Glyphs.TopLeft && c.Content != th.Glyphs.Horizontal && c.Content != th.Glyphs.TopRight {
							if c.Content != " " && c.Content != "" && (!sameColor(c.Style.Fg, fg) || !sameColor(c.Style.Bg, edge)) {
								t.Fatalf("title cell %d %q has style %+v", x, c.Content, c.Style)
							}
							continue
						}
						if !sameColor(c.Style.Fg, edge) || c.Style.Bg != nil {
							t.Fatalf("edge cell %d %q has style %+v, want foreground %v and no background", x, c.Content, c.Style, edge)
						}
					}
				})
			}
		}
	}
}
