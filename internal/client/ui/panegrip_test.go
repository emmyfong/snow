package ui

import (
	"slices"
	"testing"
)

func TestPaneGrips(t *testing.T) {
	panes := []WindowPane{
		{Y: 1, W: 12, H: 4},
		{Y: 6, W: 12, H: 4},
		{X: 13, Y: 1, W: 3, H: 9, Focused: true},
	}
	want := []PaneGrip{{Index: 0}, {Index: 1, Y: 5}}
	if got := PaneGrips(panes, 16, 10); !slices.Equal(got, want) {
		t.Fatalf("grips %+v, want %+v", got, want)
	}
	for width := 1; width <= 20; width++ {
		p := []WindowPane{{Y: 1, W: width, H: 3, Kind: "chat", Focused: true}}
		for _, grip := range PaneGrips(p, width, 4) {
			for _, b := range PaneButtons(p, width, 4) {
				if grip.X >= b.X && grip.X < b.X+b.W {
					t.Errorf("width %d: grip %+v overlaps button %+v", width, grip, b)
				}
			}
		}
	}
}
