package ui

import (
	"fmt"
	"image/color"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/emmyfong/snow/internal/client/theme"
)

// agentTabs is a bar with each agent state, one waiting window that is
// shown, and a shell window with no agent.
var agentTabs = []Tab{
	{Index: 0, Name: "agents", Agent: MarkIdle},
	{Index: 1, Name: "planner", Agent: MarkWorking},
	{Index: 2, Name: "builder", Agent: MarkNeedsYou},
	{Index: 3, Name: "reviewer", Agent: MarkNeedsYou, Active: true},
	{Index: 4, Name: "terminal"},
}

// TestStatusBarAgentStates: each state shows its glyph after the window's
// name, and a window that needs the user stands out, in every built-in
// theme. The bar draws on its own token colors, not the terminal's
// background, so one golden per theme covers light and dark terminals.
func TestStatusBarAgentStates(t *testing.T) {
	for _, th := range theme.Builtin() {
		t.Run(strings.ReplaceAll(th.Name, " ", "_"), func(t *testing.T) {
			golden.RequireEqual(t, WindowBar(th, WindowBarOptions{Width: 100, Session: "rename-fix", Tabs: agentTabs}))
		})
	}
	got := ansi.Strip(WindowBar(theme.Default(), WindowBarOptions{Width: 100, Session: "s", Tabs: agentTabs}))
	for _, want := range []string{"0 agents ○", "1 planner ◐", "2 builder ●", "3 reviewer* ●", "4 terminal "} {
		if !strings.Contains(got, want) {
			t.Errorf("bar %q lacks %q", got, want)
		}
	}
}

// TestNeedsYouStandsOut: a waiting window uses the prompt colors, unlike a
// plain tab and the shown window's tab.
func TestNeedsYouStandsOut(t *testing.T) {
	th := theme.Default()
	tab := func(tb Tab) string {
		return WindowBar(th, WindowBarOptions{Width: 40, Session: "s", Tabs: []Tab{tb}})
	}
	plain := tab(Tab{Index: 1, Name: "dev", Agent: MarkWorking})
	waiting := tab(Tab{Index: 1, Name: "dev", Agent: MarkNeedsYou})
	active := tab(Tab{Index: 1, Name: "dev", Active: true})
	if waiting == plain || waiting == active {
		t.Fatal("a window that needs you looks like another tab")
	}
	if !strings.Contains(waiting, colorCode(th.PromptBG)) {
		t.Fatalf("waiting tab %q is not in the prompt colors", waiting)
	}
}

// TestTabSpansWithStates: spans cover the glyphs, so a click on one still
// finds its window, also when the bar is cut short.
func TestTabSpansWithStates(t *testing.T) {
	tests := []struct {
		name  string
		width int
		want  []string
	}{
		{"all fit", 100, []string{" 0 agents ○ ", " 1 planner ◐ ", " 2 builder ● ", " 3 reviewer* ●", " 4 terminal "}},
		{"cut short", 40, []string{" 0 agents ○ ", " 1 planner ◐ ", " 2 …"}},
	}
	for _, tt := range tests {
		o := WindowBarOptions{Width: tt.width, Session: "s", Tabs: agentTabs}
		bar := ansi.Strip(WindowBar(theme.Default(), o))
		var got []string
		_, spans := WindowBarRow(theme.Default(), o)
		for _, sp := range spans {
			if sp.Kind != TopBarTab {
				continue
			}
			got = append(got, ansi.Cut(bar, sp.X, sp.X+sp.W))
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("%s: text under spans = %q, want %q (bar %q)", tt.name, got, tt.want, bar)
		}
	}
}

// TestStatusBarNoAgentUnchanged: a window with no agent draws exactly as
// before agent marks existed: no glyph, no extra cell.
func TestStatusBarNoAgentUnchanged(t *testing.T) {
	for _, th := range theme.Builtin() {
		o := WindowBarOptions{Width: 60, Session: "api", Tabs: []Tab{{Index: 0, Name: "dev"}, {Index: 1, Name: "logs", Active: true}}}
		got := ansi.Strip(WindowBar(th, o))
		if want := " api " + th.Glyphs.Dropdown + "  0 dev │ 1 logs* " + th.Glyphs.Close + " "; !strings.HasPrefix(got, want) {
			t.Errorf("%s: bar %q, want it to start %q", th.Name, got, want)
		}
	}
}

// TestAgentMarkPlainFallback: a terminal with no colors gets ASCII marks.
func TestAgentMarkPlainFallback(t *testing.T) {
	th := theme.Default()
	th.Glyphs.AgentIdle, th.Glyphs.AgentWorking, th.Glyphs.AgentNeedsYou = "-", "~", "!"
	got := ansi.Strip(WindowBar(th, WindowBarOptions{Width: 100, Session: "s", Tabs: agentTabs}))
	for _, want := range []string{"0 agents -", "1 planner ~", "2 builder !"} {
		if !strings.Contains(got, want) {
			t.Errorf("bar %q lacks %q", got, want)
		}
	}
}

// colorCode is the escape code parameters that set c as the background.
func colorCode(c color.Color) string {
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("48;2;%d;%d;%d", r>>8, g>>8, b>>8)
}

// TestListAlert: an alert sits at the row's right end in the prompt
// colors, selected or not, and stays when the row is cut to fit.
func TestListAlert(t *testing.T) {
	th := theme.Default()
	items := []ListItem{
		{Cols: []string{"api", "running", "2m ago"}, Alert: "● needs you (2)"},
		{Cols: []string{"docs", "running", "1h ago"}},
	}
	for _, width := range []int{60, 30, 24} {
		for _, sel := range []int{0, 1} {
			out := List(th, ListOptions{Items: items, Selected: sel, Width: width})
			rows := strings.Split(out, "\n")
			for i, r := range rows {
				if w := ansi.StringWidth(r); w != width {
					t.Fatalf("width %d, selected %d: row %d is %d wide", width, sel, i, w)
				}
			}
			plain := ansi.Strip(rows[0])
			if !strings.HasSuffix(plain, " ● needs you (2) ") || !strings.HasPrefix(strings.TrimLeft(plain, "> "), "api") {
				t.Fatalf("width %d: row %q, want the name and the alert at the end", width, plain)
			}
			if !strings.Contains(rows[0], colorCode(th.PromptBG)) {
				t.Fatalf("width %d, selected %d: the alert is not in the prompt colors", width, sel)
			}
			if strings.Contains(ansi.Strip(rows[1]), "needs") {
				t.Fatalf("the plain row has an alert: %q", rows[1])
			}
		}
	}
	// Too narrow for the alert: the row still fits, with no alert.
	if out := List(th, ListOptions{Items: items, Selected: -1, Width: 12}); ansi.StringWidth(strings.Split(out, "\n")[0]) != 12 {
		t.Fatalf("narrow list %q", out)
	}
}

// TestStatusBarDrivenMark: a window an agent types into shows the driven
// glyph after its name, in every built-in theme.
func TestStatusBarDrivenMark(t *testing.T) {
	for _, th := range theme.Builtin() {
		t.Run(strings.ReplaceAll(th.Name, " ", "_"), func(t *testing.T) {
			out := WindowBar(th, WindowBarOptions{Width: 40, Session: "api", Tabs: []Tab{
				{Index: 1, Name: "dev", Driven: true},
			}})
			golden.RequireEqual(t, out)
			if want := "dev " + th.Glyphs.Driven; !strings.Contains(ansi.Strip(out), want) {
				t.Errorf("%s: status %q lacks %q", th.Name, ansi.Strip(out), want)
			}
		})
	}
}
