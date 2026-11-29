package ui

import (
	"bytes"
	"image/color"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/emmyfong/snow/internal/client/theme"
)

// TestPaneNameOnBorder: a name keeps one rule cell before it, one space on
// each side, and the rule after it; control characters turn into spaces.
func TestPaneNameOnBorder(t *testing.T) {
	for _, tt := range []struct {
		name  string
		width int
		want  string
	}{
		{"long-name", 8, "─ lon… ─"},
		{"漢字界abc", 7, "─ 漢… ─"},
		{"\x1b[31mdev\x1b[0m\x00\r\napi\t!", 30, "─ dev api    ! " + strings.Repeat("─", 15)},
		{"\u0301", 4, "────"},
	} {
		panes := []WindowPane{{Y: 1, W: tt.width, H: 2, Name: tt.name, Lines: []string{"body"}}}
		rows := plain(Window(theme.Default(), WindowOptions{Width: tt.width, Height: 3, Panes: panes}))
		if rows[0] != tt.want {
			t.Errorf("name %q: header %q, want %q", tt.name, rows[0], tt.want)
		}
		if !strings.HasPrefix(rows[1], "body"[:min(4, tt.width)]) {
			t.Errorf("name changed content row: %q", rows[1])
		}
		for _, row := range rows {
			if w := ansi.StringWidth(row); w != tt.width {
				t.Errorf("name %q: row width %d, want %d: %q", tt.name, w, tt.width, row)
			}
		}
	}
}

// TestPaneNameKeepsSpaces: each name on a top rule has one rule cell, one
// space, the name, one space, and then rule cells up to the next junction.
func TestPaneNameKeepsSpaces(t *testing.T) {
	g := theme.Default().Glyphs
	for _, tt := range []struct {
		desc   string
		width  int
		height int
		panes  []WindowPane
		row    int
		want   string
	}{
		{
			desc: "side by side", width: 31, height: 3,
			panes: []WindowPane{
				{X: 0, Y: 1, W: 15, H: 2, Name: "sh"},
				{X: 16, Y: 1, W: 15, H: 2, Name: "logs"},
			},
			want: "─ sh ──────────┬─ logs ────────",
		},
		{
			desc: "below a divider", width: 20, height: 4, row: 2,
			panes: []WindowPane{
				{X: 0, Y: 1, W: 20, H: 1, Name: "top"},
				{X: 0, Y: 3, W: 20, H: 1, Name: "low"},
			},
			want: "─ low " + strings.Repeat("─", 14),
		},
		{
			// Rectangles describe content, so a pane at row 0 has no top
			// border and its name is not drawn over its first content row.
			desc: "no top border", width: 20, height: 3,
			panes: []WindowPane{
				{X: 0, Y: 0, W: 20, H: 1, Name: "top", Lines: []string{"abc"}},
				{X: 0, Y: 2, W: 20, H: 1, Name: "low"},
			},
			want: "abc" + strings.Repeat(" ", 17),
		},
		{
			desc: "fills the run", width: 8, height: 3,
			panes: []WindowPane{{Y: 1, W: 8, H: 2, Name: "abcd"}},
			want:  "─ abcd ─",
		},
		{
			desc: "before buttons", width: 30, height: 3,
			panes: []WindowPane{{Y: 1, W: 30, H: 2, Name: "chat", Focused: true, Kind: "chat"}},
			want: "─ chat " + strings.Repeat("─", 11) +
				"[" + g.Model + "]─[" + g.Zoom + "]─[" + g.Close + "]─",
		},
	} {
		t.Run(tt.desc, func(t *testing.T) {
			rows := plain(Window(theme.Default(), WindowOptions{Width: tt.width, Height: tt.height, Panes: tt.panes}))
			if rows[tt.row] != tt.want {
				t.Errorf("row %d = %q, want %q", tt.row, rows[tt.row], tt.want)
			}
		})
	}
}

// TestPaneNameEllipsis: a name longer than its run ends with "…" and a
// space, and never draws over the rule cell or junction that ends the run.
func TestPaneNameEllipsis(t *testing.T) {
	g := theme.Default().Glyphs
	for _, tt := range []struct {
		desc  string
		width int
		panes []WindowPane
		want  string
	}{
		{"ascii", 8, []WindowPane{{Y: 1, W: 8, H: 2, Name: "long-name"}}, "─ lon… ─"},
		{"wide glyph at the cut", 6, []WindowPane{{Y: 1, W: 6, H: 2, Name: "漢字界abc"}}, "─ … ──"},
		{"one cell left", 5, []WindowPane{{Y: 1, W: 5, H: 2, Name: "long-name"}}, "─ … ─"},
		{"no room", 4, []WindowPane{{Y: 1, W: 4, H: 2, Name: "long-name"}}, "────"},
		{"beside a junction", 19, []WindowPane{
			{X: 0, Y: 1, W: 9, H: 2, Name: "long-name"},
			{X: 10, Y: 1, W: 9, H: 2, Name: "x"},
		}, "─ long… ─┬─ x ─────"},
		{"at the buttons", 30, []WindowPane{{Y: 1, W: 30, H: 2, Name: strings.Repeat("n", 50), Focused: true, Kind: "chat"}},
			"─ " + strings.Repeat("n", 13) + "… ─" + "[" + g.Model + "]─[" + g.Zoom + "]─[" + g.Close + "]─"},
	} {
		t.Run(tt.desc, func(t *testing.T) {
			rows := plain(Window(theme.Default(), WindowOptions{Width: tt.width, Height: 3, Panes: tt.panes}))
			if rows[0] != tt.want {
				t.Errorf("header %q, want %q", rows[0], tt.want)
			}
			for _, row := range rows {
				if w := ansi.StringWidth(row); w != tt.width {
					t.Errorf("row width %d, want %d: %q", w, tt.width, row)
				}
			}
		})
	}
}

// TestPaneNameStyle: a name uses the default text color, which is th.Text
// in theme mode, so it stays readable on a light terminal background. A
// focused name is bold, and a driven name uses the accent color. The rule
// after the name keeps its own color.
func TestPaneNameStyle(t *testing.T) {
	th := theme.Default()
	th.Text = lipgloss.Color("#123456")
	th.Border = lipgloss.Color("#222222")
	th.FocusBorder = lipgloss.Color("#00ff00")
	th.Accent = lipgloss.Color("#ff0000")
	for _, tt := range []struct {
		desc            string
		focused, driven bool
		fg, rule        color.Color
	}{
		{"unfocused", false, false, nil, th.Border},
		{"focused", true, false, nil, th.FocusBorder},
		{"driven", false, true, th.Accent, th.Accent},
		{"focused and driven", true, true, th.Accent, th.Accent},
	} {
		t.Run(tt.desc, func(t *testing.T) {
			panes := []WindowPane{{Y: 1, W: 20, H: 2, Name: "sh", Focused: tt.focused, Driven: tt.driven}}
			scr := cellsOf(Window(th, WindowOptions{Width: 20, Height: 3, Panes: panes}), 20, 3)
			for x := 1; x <= 4; x++ {
				c := scr.CellAt(x, 0)
				if !sameColor(c.Style.Fg, tt.fg) {
					t.Errorf("cell %d %q: fg %v, want %v", x, c.Content, c.Style.Fg, tt.fg)
				}
				if bold := c.Style.Attrs&uv.AttrBold != 0; bold != tt.focused {
					t.Errorf("cell %d %q: bold %v, want %v", x, c.Content, bold, tt.focused)
				}
			}
			for _, x := range []int{0, 5} {
				if c := scr.CellAt(x, 0); !sameColor(c.Style.Fg, tt.rule) || c.Style.Attrs&uv.AttrBold != 0 {
					t.Errorf("rule cell %d: style %+v, want plain fg %v", x, c.Style, tt.rule)
				}
			}
		})
	}
}

// TestPaneNameNoColor: in a terminal with no colors th.Text is nil. Names
// then draw with no color and no panic, and bold still marks the focused
// pane where the terminal shows text styles.
func TestPaneNameNoColor(t *testing.T) {
	for _, p := range []colorprofile.Profile{colorprofile.ASCII, colorprofile.NoTTY} {
		t.Run(p.String(), func(t *testing.T) {
			th := theme.Default().For(p)
			if th.Text != nil {
				t.Fatalf("Text = %v, want nil", th.Text)
			}
			panes := []WindowPane{
				{X: 0, Y: 1, W: 15, H: 2, Name: "sh", Focused: true},
				{X: 16, Y: 1, W: 15, H: 2, Name: "logs", Driven: true},
			}
			out := Window(th, WindowOptions{Width: 31, Height: 3, Panes: panes})
			// The profile writer below drops every color, so check the
			// colors before it: Border and Accent are still set here.
			raw := cellsOf(out, 31, 3)
			for x := 1; x <= 4; x++ {
				if c := raw.CellAt(x, 0); c.Style.Fg != nil {
					t.Errorf("before the writer, cell %d %q: fg %v, want none", x, c.Content, c.Style.Fg)
				}
			}
			for x := 17; x <= 22; x++ {
				if c := raw.CellAt(x, 0); !sameColor(c.Style.Fg, th.Accent) {
					t.Errorf("before the writer, cell %d %q: fg %v, want accent %v", x, c.Content, c.Style.Fg, th.Accent)
				}
			}
			var buf bytes.Buffer
			w := colorprofile.Writer{Forward: &buf, Profile: p}
			if _, err := w.Write([]byte(out)); err != nil {
				t.Fatal(err)
			}
			scr := cellsOf(buf.String(), 31, 3)
			if got := strings.TrimRight(scr.Line(0).String(), " "); !strings.HasPrefix(got, "─ sh ") || !strings.Contains(got, "─ logs ") {
				t.Fatalf("header %q lacks padded names", got)
			}
			for _, x := range []int{1, 2, 3, 4, 17, 18, 19, 20, 21, 22} {
				if c := scr.CellAt(x, 0); c.Style.Fg != nil {
					t.Errorf("cell %d %q: fg %v, want none", x, c.Content, c.Style.Fg)
				}
			}
			wantBold := p == colorprofile.ASCII
			if bold := scr.CellAt(2, 0).Style.Attrs&uv.AttrBold != 0; bold != wantBold {
				t.Errorf("focused name bold %v, want %v", bold, wantBold)
			}
			if scr.CellAt(18, 0).Style.Attrs&uv.AttrBold != 0 {
				t.Error("unfocused name is bold")
			}
		})
	}
}

// cellsOf parses rendered output into cells, so a test can read the text
// and style of each cell.
func cellsOf(out string, w, h int) uv.ScreenBuffer {
	scr := uv.NewScreenBuffer(w, h)
	uv.NewStyledString(out).Draw(scr, scr.Bounds())
	return scr
}

// sameColor reports whether a and b are both unset or the same color.
func sameColor(a, b color.Color) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	ar, ag, ab, aa := a.RGBA()
	br, bg, bb, ba := b.RGBA()
	return ar == br && ag == bg && ab == bb && aa == ba
}
