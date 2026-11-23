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
	}}})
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
	b.SetTasks([]api.AgentTasks{{Pane: 4, Tasks: []api.RuntimeTask{{ID: "unknown-run", Description: "Unstoppable task", State: "running"}}}})
	view = ansi.Strip(strings.Join(b.Lines(theme.Default(), 120, 12), "\n"))
	if !strings.Contains(view, "stop unavailable: no run identity") {
		t.Fatalf("task without a run does not say why stop is unavailable:\n%s", view)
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
