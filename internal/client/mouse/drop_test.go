package mouse

import (
	"testing"

	"github.com/emmyfong/snow/pkg/api"
)

func TestZoneAt(t *testing.T) {
	panes := []api.PaneInfo{
		{ID: 1, Rect: api.Rect{W: 40, H: 24}},
		{ID: 2, Rect: api.Rect{X: 41, W: 39, H: 24}},
	}
	for _, tc := range []struct {
		name   string
		x, y   int
		kind   ZoneKind
		side   string
		target int
	}{
		{"left quarter", 41, 12, SideZone, api.DirLeft, 2},
		{"right quarter", 75, 12, SideZone, api.DirRight, 2},
		{"top quarter", 60, 2, SideZone, api.DirUp, 2},
		{"bottom quarter", 60, 21, SideZone, api.DirDown, 2},
		{"center", 60, 12, SwapZone, "", 2},
		{"dragged pane", 23, 12, NoZone, "", 0},
		{"divider", 40, 12, NoZone, "", 0},
		{"outside", 80, 12, NoZone, "", 0},
		{"left edge", 3, 12, EdgeZone, api.DirLeft, 0},
		{"right edge", 77, 12, EdgeZone, api.DirRight, 0},
		{"bottom edge", 50, 22, EdgeZone, api.DirDown, 0},
		{"top edge wins at corner", 1, 0, EdgeZone, api.DirUp, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			z := ZoneAt(panes, 1, tc.x, tc.y, 80, 24)
			if z.Kind != tc.kind || z.Side != tc.side || z.Target != tc.target {
				t.Fatalf("zone %+v, want kind %v side %q target %d", z, tc.kind, tc.side, tc.target)
			}
		})
	}
}

func TestZoneTooSmall(t *testing.T) {
	for _, tc := range []struct {
		name       string
		w, h, x, y int
		kind       ZoneKind
	}{
		{"side columns under minimum", 20, 3, 10, 11, NoZone},
		{"side columns at minimum", 21, 3, 10, 11, SideZone},
		{"side rows under minimum", 10, 6, 15, 10, NoZone},
		{"side rows at minimum", 10, 7, 15, 10, SideZone},
		{"tiny target can swap", 3, 3, 11, 11, SwapZone},
	} {
		t.Run(tc.name, func(t *testing.T) {
			panes := []api.PaneInfo{{ID: 2, Rect: api.Rect{X: 10, Y: 10, W: tc.w, H: tc.h}}}
			if z := ZoneAt(panes, 1, tc.x, tc.y, 80, 40); z.Kind != tc.kind {
				t.Errorf("zone %+v, want kind %v", z, tc.kind)
			}
		})
	}
	if z := ZoneAt(nil, 1, 0, 8, 20, 24); z.Kind != NoZone {
		t.Errorf("20 columns returned %+v", z)
	}
	if z := ZoneAt(nil, 1, 0, 8, 21, 24); z.Kind != EdgeZone {
		t.Errorf("21 columns returned %+v", z)
	}
}

func TestZoneArea(t *testing.T) {
	panes := []api.PaneInfo{{ID: 2, Rect: api.Rect{X: 21, Y: 3, W: 40, H: 20}}}
	for _, tc := range []struct {
		x, y int
		want api.Rect
	}{
		{21, 12, api.Rect{X: 21, Y: 3, W: 20, H: 20}},
		{60, 12, api.Rect{X: 42, Y: 3, W: 19, H: 20}},
		{40, 12, panes[0].Rect},
		{79, 12, api.Rect{X: 41, W: 39, H: 27}},
		{40, 26, api.Rect{Y: 14, W: 80, H: 13}},
	} {
		if z := ZoneAt(panes, 1, tc.x, tc.y, 80, 27); z.Area != tc.want {
			t.Errorf("(%d,%d) area %+v, want %+v", tc.x, tc.y, z.Area, tc.want)
		}
	}
}

func TestZoneEdgeBandWins(t *testing.T) {
	panes := []api.PaneInfo{{ID: 2, Rect: api.Rect{W: 80, H: 24}}}
	if z := ZoneAt(panes, 1, 40, 1, 80, 24); z.Kind != EdgeZone || z.Side != api.DirUp {
		t.Fatalf("zone over pane's top quarter %+v, want top edge", z)
	}
}
