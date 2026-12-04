// Package agents shows the server's agent list (api.AgentList): the agents
// board, which lists every agent of the session, and the needs-you inbox,
// which lists every agent that waits for the user. Both jump to the
// agent's pane; the user answers there.
package agents

import (
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/emmyfong/snow/internal/client/picker"
	"github.com/emmyfong/snow/internal/client/roletext"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/internal/client/ui"
	"github.com/emmyfong/snow/pkg/api"
)

// page is how many rows PgUp and PgDn move.
const page = 5

// boardChrome is the rows the board spends beside the list: two frame
// edges, the summary row, two blank rows, and the key hints.
const boardChrome = 6

// Smallest window the board draws in.
const minBoardWidth, minBoardHeight = 30, boardChrome + 1

// Board is the agents board: every agent of one session, one row each,
// over the whole window area. It is a popup: the session screen gives it
// keys and clicks until it closes.
type Board struct {
	session  string
	agents   []api.AgentInfo  // the session's, by window and pane
	tasks    []api.AgentTasks // runtime tasks grouped by chat pane
	pane     int              // the selected agent's pane, or 0
	taskPane int
	taskID   string
	usage    bool // show the est. cost of chat agents
	omitted  int  // runtime tasks omitted from the pane state frame
	now      func() time.Time
	log      []api.AgentMessage // the session's messages, oldest first (log.go)
	paused   []api.AgentChain   // the session's paused exchanges (log.go)
	cmd      *api.Command       // the log action the user chose (log.go)
}

// NewBoard returns the board of session with no agents yet. Usage shows
// the estimated cost of chat agents, as their top bar does.
func NewBoard(session string, usage bool, now func() time.Time) *Board {
	return &Board{session: session, usage: usage, now: now}
}

// SetAgents shows the agents of the board's session in all, the server's
// whole list. The selection stays on the same agent; when that one is
// gone, it moves to the first agent that needs the user, else the first.
func (b *Board) SetAgents(all []api.AgentInfo) {
	b.agents = b.agents[:0]
	for _, a := range all {
		if a.Session == b.session {
			b.agents = append(b.agents, a)
		}
	}
	if b.index() >= 0 {
		return
	}
	b.pane = 0
	if i := slices.IndexFunc(b.agents, func(a api.AgentInfo) bool { return a.State == api.AgentNeedsYou }); i >= 0 {
		b.pane = b.agents[i].Pane
	} else if len(b.agents) > 0 {
		b.pane = b.agents[0].Pane
	}
}

// SetTasks shows runtime tasks grouped by their chat pane. Selection stays
// on the same task when it remains in the new list.
func (b *Board) SetTasks(all []api.AgentTasks, omitted int) {
	b.tasks = b.tasks[:0]
	b.omitted = omitted
	for _, group := range all {
		if b.chat(group.Pane) {
			b.tasks = append(b.tasks, api.AgentTasks{Pane: group.Pane, Tasks: append([]api.RuntimeTask(nil), group.Tasks...)})
		}
	}
	if _, _, ok := b.TaskChoice(); !ok {
		b.taskPane, b.taskID = 0, ""
	}
}

func (b *Board) chat(pane int) bool {
	return slices.ContainsFunc(b.agents, func(a api.AgentInfo) bool { return a.Pane == pane && a.Kind == api.AgentKindChat })
}

// TaskChoice returns the selected runtime task and its chat pane.
func (b *Board) TaskChoice() (int, api.RuntimeTask, bool) {
	if b.taskID == "" {
		return 0, api.RuntimeTask{}, false
	}
	for _, group := range b.tasks {
		if group.Pane != b.taskPane {
			continue
		}
		for _, task := range group.Tasks {
			if task.ID == b.taskID {
				return group.Pane, task, true
			}
		}
	}
	return 0, api.RuntimeTask{}, false
}

// index is the selected agent's row, or -1.
func (b *Board) index() int {
	return slices.IndexFunc(b.agents, func(a api.AgentInfo) bool { return a.Pane == b.pane })
}

// Choice returns the selected agent's pane, and false when no agent is
// listed.
func (b *Board) Choice() (int, bool) { return b.pane, b.index() >= 0 }

// Key handles one key press: arrows, j and k, PgUp, PgDn, Home, and End
// move; Enter accepts the selected agent; Esc and q close.
func (b *Board) Key(k tea.Key) picker.Result {
	// The log actions apply whether or not runtime tasks are listed, so
	// they run before the task navigation, which ignores other keys.
	if k.Text == "r" || k.Text == "d" {
		return b.logKey(k)
	}
	if len(b.tasks) > 0 {
		return b.taskKey(k)
	}
	return b.keyAgent(k)
}

// logKey runs the log action bound to the key k, if the log offers one.
func (b *Board) logKey(k tea.Key) picker.Result {
	for _, a := range b.actions() {
		if a.key == k.Text {
			b.cmd = a.cmd
			return picker.Accepted
		}
	}
	return picker.Open
}

func (b *Board) keyAgent(k tea.Key) picker.Result {
	n := len(b.agents)
	i := max(b.index(), 0)
	switch {
	case k.Code == tea.KeyEscape || k.Text == "q":
		return picker.Cancelled
	case k.Code == tea.KeyEnter:
		if n == 0 {
			return picker.Cancelled
		}
		return picker.Accepted
	case n == 0:
		return picker.Open
	case k.Code == tea.KeyUp || k.Text == "k":
		i = picker.Move(i, -1, n)
	case k.Code == tea.KeyDown || k.Text == "j":
		i = picker.Move(i, 1, n)
	case k.Code == tea.KeyPgUp:
		i = max(i-page, 0)
	case k.Code == tea.KeyPgDown:
		i = min(i+page, n-1)
	case k.Code == tea.KeyHome:
		i = 0
	case k.Code == tea.KeyEnd:
		i = n - 1
	}
	b.pane = b.agents[i].Pane
	return picker.Open
}

// boardLayout is the drawn board and where its rows are.
type boardLayout struct {
	box       string
	top       int   // the window row of the first list row
	index     []int // the agent on each list row
	actionRow int   // the window row of the log's buttons, or 0
	acts      []boardAction
	spans     []ui.ButtonSpan
}

func (b *Board) layout(th theme.Theme, cols, rows int) (boardLayout, bool) {
	if cols < minBoardWidth || rows < minBoardHeight {
		return boardLayout{}, false
	}
	inner := cols - 2
	n := rows - boardChrome
	muted := lipgloss.NewStyle().Foreground(th.Muted)
	body := []string{" " + b.summary()}
	body = append(body, "")
	// The agents keep at least three rows; the message section takes the rest it needs.
	acts := b.actions()
	bar := 0
	if len(acts) > 0 {
		bar = 1
	}
	log := b.logLines(th, inner-1, n-3-bar)
	var index []int
	if len(b.agents) == 0 {
		body = append(body, " "+muted.Render("No agents in this session."))
	} else {
		items := b.items(th.Glyphs)
		items = fitAgentStates(th, items, make([]paneRow, len(items)), inner-1, 2)
		var list string
		list, index = ui.ListRows(th, ui.ListOptions{Items: items, Selected: b.index(), Width: inner - 1, Height: n - len(log) - bar})
		for _, l := range strings.Split(list, "\n") {
			body = append(body, " "+l)
		}
	}
	body = append(body, log...)
	var actionRow int
	var spans []ui.ButtonSpan
	if len(acts) > 0 {
		labels := make([]string, len(acts))
		for i, a := range acts {
			labels[i] = a.label
		}
		o := ui.ButtonRowOptions{Width: inner - 1, Choices: labels}
		actionRow = len(body) + 1
		body = append(body, " "+ui.ButtonRow(th, o))
		spans = ui.ButtonRowSpans(o)
	}
	for len(body) < n+2 {
		body = append(body, "")
	}
	hints := []ui.Hint{{Key: "enter", Desc: "go to pane"}, {Key: "↑↓", Desc: "select"}, {Key: "esc", Desc: "close"}}
	for _, a := range acts {
		hints = append(hints, ui.Hint{Key: a.key, Desc: strings.ToLower(a.label)})
	}
	body = append(body, "", " "+ui.KeyHints(th, hints, inner-1))
	box := ui.Panel(th, ui.PanelOptions{Title: "Agents in " + b.session, Body: strings.Join(body, "\n"), Width: cols})
	return boardLayout{box: box, top: 3, index: index, actionRow: actionRow, acts: acts, spans: spans}, true
}

// summary counts the agents, those that need the user, and, with usage
// on, the session's estimated cost.
func (b *Board) summary() string {
	waiting, cost, priced := 0, 0.0, false
	for _, a := range b.agents {
		if a.State == api.AgentNeedsYou {
			waiting++
		}
		if a.Cost > 0 {
			cost, priced = cost+a.Cost, true
		}
	}
	out := count(len(b.agents), "agent", "agents")
	if waiting > 0 {
		out += ", " + count(waiting, "needs you", "need you")
	}
	if b.usage && priced {
		out += ", " + ui.Dollars(cost) + " est."
	}
	if b.omitted > 0 {
		out += ", " + count(b.omitted, "task omitted", "tasks omitted")
	}
	return out
}

// items is one list row per agent: its window, kind, state, how long it
// has been in that state, its folder, and for a chat its model and cost,
// or for an agent Snow started, the role it started with and whether Claude
// Code enforces its limits, and its worktree's branch.
// A row whose agent needs the user ends in an alert that says what it
// waits for, in the prompt colors.
func (b *Board) items(g theme.Glyphs) []ui.ListItem {
	now := b.now()
	items := make([]ui.ListItem, len(b.agents))
	for i, a := range b.agents {
		state := stateText(a.State, g)
		if a.Doing != "" {
			state += ": " + a.Doing
		}
		cols := []string{place(a), kindName(a.Kind), state, span(now.Sub(a.Since)), ui.FolderName(projectFolder(a))}
		// The role and the branch share a cell: columns line up across
		// rows, and a chat's model would set a separate cell's width. The
		// role's limits come first, so a cut row still shows them.
		var extra []string
		if a.Role != "" {
			extra = append(extra, roletext.Short(a.PermissionMode, a.ReadOnly)+": "+a.Role)
		}
		if a.Branch != "" {
			extra = append(extra, a.Branch)
		}
		if len(extra) > 0 {
			cols = append(cols, strings.Join(extra, "  "))
		}
		if a.Kind == api.AgentKindChat {
			model := a.Model
			if b.usage && a.Cost > 0 {
				model += "  " + ui.Dollars(a.Cost) + " est."
			}
			cols = append(cols, model)
		}
		items[i] = ui.ListItem{Cols: cols}
		if a.State == api.AgentNeedsYou {
			items[i].Alert = waitText(a)
		}
	}
	return items
}

// View draws the board over a window area of cols by rows cells and
// returns the box with the cell of its top-left corner. It returns "" when
// the area is too small; the keys still answer.
func (b *Board) View(th theme.Theme, cols, rows int) (box string, x, y int) {
	l, ok := b.layout(th, cols, rows)
	if !ok {
		return "", 0, 0
	}
	return l.box, 0, 0
}

// Click handles a left click at window cell x, y. A click on an agent's
// row accepts it; any other click does nothing.
func (b *Board) Click(th theme.Theme, cols, rows, x, y int) picker.Result {
	l, ok := b.layout(th, cols, rows)
	if !ok {
		return picker.Cancelled
	}
	if r := y - l.top; x > 0 && x < cols-1 && r >= 0 && r < len(l.index) {
		b.pane = b.agents[l.index[r]].Pane
		return picker.Accepted
	}
	if l.actionRow > 0 && y == l.actionRow {
		// The button row starts two cells in: the frame and the indent.
		for _, sp := range l.spans {
			if x >= sp.X+2 && x < sp.X+2+sp.W && sp.Index < len(l.acts) {
				b.cmd = l.acts[sp.Index].cmd
				return picker.Accepted
			}
		}
	}
	return picker.Open
}

// count is n with the singular or the plural word.
func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}
