package agents

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/pkg/api"
)

func subtasksBoard() *Board {
	now := base
	b := NewBoard("work", true, func() time.Time { return now })
	b.SetAgents([]api.AgentInfo{{Session: "work", Window: 1, WindowName: "chat", Pane: 4, Kind: api.AgentKindChat, Folder: "/home/em/snow", State: api.AgentWorking, Since: now.Add(-2 * time.Minute), Model: "claude-code/default", Cost: 0.42}})
	b.SetTasks([]api.AgentTasks{{Pane: 4, Tasks: []api.RuntimeTask{
		{ID: "1-root", Run: "run-1", Description: "Run the tests", State: "running"},
		{ID: "2-child", Run: "run-1", Parent: "1-root", Depth: 1, Description: "Read the specification", State: "completed"},
		{ID: "3-independent", Run: "run-1", Description: "Check the diff", State: "running"},
	}}}, 0)
	return b
}

func TestSubtaskRows(t *testing.T) {
	b := subtasksBoard()
	view := ansi.Strip(strings.Join(b.Lines(theme.Default(), 120, 12), "\n"))
	root := strings.Index(view, "Run the tests")
	child := strings.Index(view, "Read the specification")
	independent := strings.Index(view, "Check the diff")
	if root < 0 || child <= root || independent <= child {
		t.Fatalf("tasks are not grouped in parent order:\n%s", view)
	}
	lines := strings.Split(view, "\n")
	childLine := lineContaining(lines, "Read the specification")
	rootLine := lineContaining(lines, "Run the tests")
	if leadingSpaces(childLine) <= leadingSpaces(rootLine) {
		t.Fatalf("child task is not indented below its parent:\n%s", view)
	}
	if !strings.Contains(childLine, "completed") || !strings.Contains(rootLine, "running") {
		t.Fatalf("task state is missing:\n%s", view)
	}
	b.SetTasks([]api.AgentTasks{{Pane: 4, Tasks: []api.RuntimeTask{{ID: "unknown-run", Description: "Unstoppable task", State: "running"}}}}, 0)
	view = ansi.Strip(strings.Join(b.Lines(theme.Default(), 120, 12), "\n"))
	if !strings.Contains(view, "stop unavailable: no run identity") {
		t.Fatalf("task without a run does not say why stop is unavailable:\n%s", view)
	}
}

func TestSubtaskLongDescriptionsPreserveStates(t *testing.T) {
	for _, width := range []int{36, 80, 120} {
		t.Run(fmt.Sprintf("width-%d", width), func(t *testing.T) {
			b := subtasksBoard()
			b.SetAgents(append(b.agents, api.AgentInfo{
				Session: "work", Window: 2, WindowName: "review", Pane: 8, Kind: api.AgentKindClaudeCode,
				Doing: strings.Repeat("x", api.MaxDoing), Role: "reviewer", PermissionMode: "plan",
				ReadOnly: true, Branch: "feat/490-agents-pane-runtime-tasks", State: api.AgentWorking, Since: base,
			}))
			b.SetTasks([]api.AgentTasks{{Pane: 4, Tasks: []api.RuntimeTask{
				{ID: "long", Run: "run-1", Description: strings.Repeat("Read source and verify ", 5), State: "running"},
				{ID: "done", Run: "run-1", Description: "Finish the verification", State: "completed"},
			}}}, 0)
			view := ansi.Strip(strings.Join(b.Lines(theme.Default(), width, 24), "\n"))
			for _, want := range []string{"Read source", "running", "completed", "$0.42 est."} {
				if !strings.Contains(view, want) {
					t.Fatalf("width %d hides %q:\n%s", width, want, view)
				}
			}
			if strings.Count(view, "$0.42 est.") < 2 {
				t.Fatalf("width %d hides the chat row's estimated cost:\n%s", width, view)
			}
			for i, line := range b.Lines(theme.Default(), width, 24) {
				if got := ansi.StringWidth(line); got > width {
					t.Fatalf("row %d is %d cells wide, want at most %d: %q", i, got, width, line)
				}
			}
		})
	}
}

func TestNarrowPanePreservesChatStatesAndCostWithoutTasks(t *testing.T) {
	b := NewBoard("work", true, func() time.Time { return base })
	b.SetAgents([]api.AgentInfo{
		{Session: "work", Window: 1, WindowName: "runtime", Pane: 4, Kind: api.AgentKindChat, State: api.AgentWorking, Since: base, Doing: strings.Repeat("x", api.MaxDoing), Model: "anthropic/claude-sonnet-5-5"},
		{Session: "work", Window: 2, WindowName: "chat", Pane: 8, Kind: api.AgentKindChat, State: api.AgentIdle, Since: base, Model: "claude-code/default", Cost: 0.42},
	})
	lines := b.Lines(theme.Default(), 36, 20)
	golden.RequireEqual(t, strings.Join(lines, "\n"))
	view := ansi.Strip(strings.Join(lines, "\n"))
	for _, want := range []string{"working", "idle", "$0.42 est."} {
		if !strings.Contains(view, want) {
			t.Fatalf("narrow pane hides %q without runtime tasks:\n%s", want, view)
		}
	}
	if strings.Count(view, "$0.42 est.") < 2 {
		t.Fatalf("narrow pane hides the chat row's cost without runtime tasks:\n%s", view)
	}
}

func TestNarrowPanePreservesStatesWithLongUnpricedModels(t *testing.T) {
	b := NewBoard("work", true, func() time.Time { return base })
	b.SetAgents([]api.AgentInfo{
		{Session: "work", Window: 1, WindowName: "runtime", Pane: 4, Kind: api.AgentKindChat, State: api.AgentWorking, Since: base, Model: "claude-code/default"},
		{Session: "work", Window: 2, WindowName: "chat", Pane: 8, Kind: api.AgentKindChat, State: api.AgentIdle, Since: base, Model: "anthropic/claude-sonnet-5-5"},
	})
	b.SetTasks([]api.AgentTasks{{Pane: 4, Tasks: []api.RuntimeTask{{ID: "task", Run: "run-1", Description: "Run tests", State: "running"}}}}, 0)
	lines := b.Lines(theme.Default(), 36, 20)
	golden.RequireEqual(t, strings.Join(lines, "\n"))
	view := ansi.Strip(strings.Join(lines, "\n"))
	for _, want := range []string{"working", "idle", "Run tests", "running"} {
		if !strings.Contains(view, want) {
			t.Fatalf("narrow pane hides %q with long model names:\n%s", want, view)
		}
	}
}

func TestCompactPanePreservesStateAndCostWithLongPricedModel(t *testing.T) {
	b := NewBoard("work", true, func() time.Time { return base })
	b.SetAgents([]api.AgentInfo{{
		Session: "work", Window: 1, WindowName: "chat", Pane: 4, Kind: api.AgentKindChat,
		State: api.AgentWorking, Since: base, Model: "custom-" + strings.Repeat("x", 60), Cost: 0.42,
	}})
	b.SetTasks([]api.AgentTasks{{Pane: 4, Tasks: []api.RuntimeTask{{
		ID: "task", Run: "run-1", Description: "Run tests", State: "running",
	}}}}, 0)
	lines := b.Lines(theme.Default(), 80, 24)
	golden.RequireEqual(t, strings.Join(lines, "\n"))
	view := ansi.Strip(strings.Join(lines, "\n"))
	for _, want := range []string{"working", "$0.42 est.", "Run tests", "running"} {
		if !strings.Contains(view, want) {
			t.Fatalf("compact pane hides %q with a long priced model:\n%s", want, view)
		}
	}
	if strings.Count(view, "$0.42 est.") < 2 {
		t.Fatalf("compact pane hides the chat row's estimated cost:\n%s", view)
	}
}

func TestFitAgentColumnPreservesEstimateSuffix(t *testing.T) {
	for _, value := range []string{"model  $0.42 est.", "model  <$0.01 est."} {
		_, suffix, ok := estimateSuffix(value)
		if !ok {
			t.Fatalf("estimateSuffix(%q) did not find its estimate", value)
		}
		if got := fitAgentColumn(value, ansi.StringWidth(suffix)); got != suffix {
			t.Fatalf("fitAgentColumn(%q) = %q, want estimate %q", value, got, suffix)
		}
	}
}

func TestAgentsPaneTinyHeights(t *testing.T) {
	for height := 1; height <= 4; height++ {
		b := subtasksBoard()
		b.Key(key(tea.KeyDown)) // selected task
		lines := b.Lines(theme.Default(), 80, height)
		if len(lines) != height {
			t.Fatalf("height %d rendered %d lines", height, len(lines))
		}
		for i, line := range lines {
			if got := ansi.StringWidth(line); got > 80 {
				t.Fatalf("height %d row %d is %d cells wide", height, i, got)
			}
		}
		view := ansi.Strip(strings.Join(lines, "\n"))
		if height < 4 && strings.Contains(view, "Stop task") {
			t.Fatalf("height %d shows a button without room for its list row:\n%s", height, strings.Join(lines, "\n"))
		}
		if height == 3 && !strings.Contains(view, "Run the tests") {
			t.Fatalf("height %d hides the task row instead of the button:\n%s", height, view)
		}
		if height == 2 {
			focus, stop := b.ClickPane(20, 1, 80, height, theme.Default())
			if focus != 0 || stop {
				t.Fatalf("height %d clicked an invisible row: focus %d, stop %v", height, focus, stop)
			}
		}
	}
	b := subtasksBoard()
	if view := ansi.Strip(strings.Join(b.Lines(theme.Default(), 80, 3), "\n")); !strings.Contains(view, "1 chat") {
		t.Fatalf("height 3 hides its one visible agent row:\n%s", view)
	}
	focus, stop := b.ClickPane(20, 1, 80, 3, theme.Default())
	if focus != 4 || stop {
		t.Fatalf("height 3 click returned focus %d, stop %v; want visible agent pane 4", focus, stop)
	}
}

func TestSubtaskLongDescriptionGolden(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {120, 40}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			b := subtasksBoard()
			b.SetAgents(append(b.agents, api.AgentInfo{
				Session: "work", Window: 2, WindowName: "review", Pane: 8, Kind: api.AgentKindClaudeCode,
				Doing: strings.Repeat("x", api.MaxDoing), Role: "reviewer", PermissionMode: "plan",
				ReadOnly: true, Branch: "feat/490-agents-pane-runtime-tasks", State: api.AgentWorking, Since: base,
			}))
			b.SetTasks([]api.AgentTasks{{Pane: 4, Tasks: []api.RuntimeTask{
				{ID: "long", Run: "run-1", Description: strings.Repeat("Read source and verify ", 5), State: "running"},
				{ID: "done", Run: "run-1", Description: "Finish the verification", State: "completed"},
			}}}, 0)
			lines := b.Lines(theme.Default(), size[0], size[1])
			golden.RequireEqual(t, strings.Join(lines, "\n"))
		})
	}
}

func TestSubtaskOmittedGolden(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {120, 40}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			b := subtasksBoard()
			b.SetTasks([]api.AgentTasks{{Pane: 4, Tasks: []api.RuntimeTask{{
				ID: "root", Run: "run-1", Description: "Run the tests", State: "running",
			}}}}, 14)
			lines := b.Lines(theme.Default(), size[0], size[1])
			golden.RequireEqual(t, strings.Join(lines, "\n"))
		})
	}
}

func TestSubtaskNarrowStopGolden(t *testing.T) {
	b := subtasksBoard()
	b.Key(key(tea.KeyDown)) // select a stoppable task
	lines := b.Lines(theme.Default(), 12, 20)
	golden.RequireEqual(t, strings.Join(lines, "\n"))
}

func TestSubtaskShortHeightGolden(t *testing.T) {
	b := subtasksBoard()
	b.Key(key(tea.KeyDown)) // select a stoppable task
	lines := b.Lines(theme.Default(), 80, 3)
	golden.RequireEqual(t, strings.Join(lines, "\n"))
}

func TestSubtaskStopButtonFitsNarrowPane(t *testing.T) {
	for width := 1; width <= 13; width++ {
		b := subtasksBoard()
		b.Key(key(tea.KeyDown))
		lines := b.Lines(theme.Default(), width, 20)
		for i, line := range lines {
			if got := ansi.StringWidth(line); got > width {
				t.Fatalf("width %d row %d is %d cells wide: %q", width, i, got, line)
			}
		}
		view := ansi.Strip(strings.Join(lines, "\n"))
		if width < 13 && strings.Contains(view, "Stop task") {
			t.Fatalf("width %d shows a clipped stop button:\n%s", width, view)
		}
		if width == 12 && !strings.Contains(view, "running") {
			t.Fatalf("width 12 hides the selected task state:\n%s", view)
		}
		_, stop := b.ClickPane(1, 18, width, 20, theme.Default())
		if stop != (width == 13) {
			t.Fatalf("width %d stop-button click = %v", width, stop)
		}
	}
}

func TestSubtaskGolden(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {120, 40}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			b := subtasksBoard()
			b.Key(key(tea.KeyDown)) // selected parent task
			lines := b.Lines(theme.Default(), size[0], size[1])
			golden.RequireEqual(t, strings.Join(lines, "\n"))
		})
	}
}

func lineContaining(lines []string, text string) string {
	for _, line := range lines {
		if strings.Contains(line, text) {
			return line
		}
	}
	return ""
}

func leadingSpaces(line string) int {
	return len(line) - len(strings.TrimLeft(line, " "))
}

// TestSubtaskRowsRealShape: Claude Code sends spawn_depth 1 for a chat's
// direct child, which has no parent link, and 2 for a grandchild, which names
// its parent. The child must sit at depth 0 with its sibling, and the
// grandchild one level under the child.
func TestSubtaskRowsRealShape(t *testing.T) {
	b := subtasksBoard()
	b.SetTasks([]api.AgentTasks{{Pane: 4, Tasks: []api.RuntimeTask{
		{ID: "a-sibling", Run: "run-1", Kind: "local_agent", Depth: 0, Description: "Top sibling", State: "running"},
		{ID: "b-child", Run: "run-1", Kind: "local_agent", Depth: 1, Description: "Direct child", State: "running"},
		{ID: "c-grand", Run: "run-1", Kind: "local_agent", Depth: 2, Parent: "b-child", Description: "Grandchild", State: "running"},
	}}}, 0)
	view := ansi.Strip(strings.Join(b.Lines(theme.Default(), 120, 16), "\n"))
	lines := strings.Split(view, "\n")
	sibling := lineContaining(lines, "Top sibling")
	child := lineContaining(lines, "Direct child")
	grand := lineContaining(lines, "Grandchild")
	if leadingSpaces(child) != leadingSpaces(sibling) {
		t.Fatalf("direct child is not at the sibling's depth:\n%s", view)
	}
	if leadingSpaces(grand) <= leadingSpaces(child) {
		t.Fatalf("grandchild is not indented below its parent:\n%s", view)
	}
}

// TestTreeBranchASCII: a high-contrast theme, whose idle glyph is "-", draws
// the task tree with ASCII branches; other themes draw box-drawing branches.
func TestTreeBranchASCII(t *testing.T) {
	tests := []struct {
		name  string
		glyph string
		last  bool
		want  string
	}{
		{"ascii middle", "-", false, "|-"},
		{"ascii last", "-", true, `\-`},
		{"box middle", "○", false, "├"},
		{"box last", "○", true, "└"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := theme.Glyphs{AgentIdle: tt.glyph}
			if got := treeBranch(g, tt.last); got != tt.want {
				t.Fatalf("treeBranch = %q, want %q", got, tt.want)
			}
		})
	}
}
