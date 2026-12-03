package agents

import (
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/internal/client/ui"
	"github.com/emmyfong/snow/pkg/api"
)

// logRowsMax is how many messages the board lists, newest first.
const logRowsMax = 5

// SetLog shows the agent messages and exchanges of the board's session.
// The board only reads them: viewing a message never starts a turn. msgs
// are oldest first, as the server sends them.
func (b *Board) SetLog(msgs []api.AgentMessage, chains []api.AgentChain) {
	b.log = b.log[:0]
	for _, m := range msgs {
		if m.Session == b.session {
			b.log = append(b.log, m)
		}
	}
	b.paused = b.paused[:0]
	for _, c := range chains {
		// A chain a plain message opened has no reason and no turns. It is
		// not a pause the user must act on.
		if c.Session == b.session && c.State == api.ChainPaused && (c.Reason != "" || c.AutoTurns > 0) {
			b.paused = append(b.paused, c)
		}
	}
}

// logLines draws the message section under the agent list in at most room
// rows: a blank row, the counts of the messages by state, the newest paused
// exchange with its reason and turn count, and the newest messages. It
// returns nil when no message is listed or room is too small for a row.
func (b *Board) logLines(th theme.Theme, width, room int) []string {
	if len(b.log) == 0 || room < 2 {
		return nil
	}
	muted := lipgloss.NewStyle().Foreground(th.Muted)
	lines := []string{"", " " + muted.Render(countText(b.log))}
	if len(b.paused) > 0 && len(lines) < room {
		lines = append(lines, " "+pausedText(b.paused[len(b.paused)-1]))
	}
	shown := min(len(b.log), logRowsMax, room-len(lines))
	if shown <= 0 {
		return lines
	}
	items := make([]ui.ListItem, 0, shown)
	for i := len(b.log) - 1; i >= 0 && len(items) < shown; i-- {
		items = append(items, messageItem(b.log[i]))
	}
	list, _ := ui.ListRows(th, ui.ListOptions{Items: items, Selected: -1, Width: width, Height: shown})
	for _, l := range strings.Split(list, "\n") {
		lines = append(lines, " "+l)
	}
	return lines
}

// messageItem is one message row: sender, recipient, task or text, and the
// state with its reason. A failed message says "failed" in its alert, so
// its state column keeps only the reason.
func messageItem(m api.AgentMessage) ui.ListItem {
	state := stateLabel(m.State)
	if m.State == api.MessageRejected {
		state = ""
	}
	if reason := ui.PlainLine(m.Reason); reason != "" {
		if state != "" {
			state += ": "
		}
		state += reason
	}
	text := m.Text
	if m.Task != "" {
		text = m.Task
	}
	item := ui.ListItem{Cols: []string{
		agentName(m.SenderName, m.Sender),
		"to " + agentName(m.RecipientName, m.Recipient),
		ui.PlainLine(text),
		state,
	}}
	if m.State == api.MessageRejected {
		item.Alert = "failed"
	}
	return item
}

// agentName is the agent's name, or its ID when it has none.
func agentName(name, id string) string {
	if name = ui.PlainLine(name); name != "" {
		return name
	}
	return ui.PlainLine(id)
}

// stateLabel names a message state in words the board shows.
func stateLabel(state string) string {
	switch state {
	case api.MessageQueued:
		return "queued"
	case api.MessageDelivered:
		return "delivered"
	case api.MessageAcknowledged:
		return "acknowledged"
	case api.MessageRejected:
		return "failed"
	case api.MessageUnknown:
		return "unknown"
	}
	return state
}

// countText counts the messages by state, in the order a user reads them.
func countText(msgs []api.AgentMessage) string {
	order := []string{api.MessageQueued, api.MessageDelivered, api.MessageAcknowledged, api.MessageRejected, api.MessageUnknown}
	var parts []string
	for _, state := range order {
		n := 0
		for _, m := range msgs {
			if m.State == state {
				n++
			}
		}
		if n > 0 {
			parts = append(parts, strconv.Itoa(n)+" "+stateLabel(state))
		}
	}
	return "Messages: " + strings.Join(parts, ", ")
}

// pausedText says why an exchange waits and how many automatic turns it
// has used of its limit.
func pausedText(c api.AgentChain) string {
	out := "Paused"
	if c.Reason != "" {
		out += ": " + c.Reason
	}
	return out + " (" + strconv.Itoa(c.AutoTurns) + " of " + strconv.Itoa(c.LimitOr()) + " automatic turns)"
}

// boardAction is an action the board offers for the message log: its key,
// the label of its button, and the command it sends.
type boardAction struct {
	key, label string
	cmd        *api.Command
}

// actions lists the log's actions that apply now: Deliver for the oldest
// queued message, and Resume for the newest paused exchange.
func (b *Board) actions() []boardAction {
	var out []boardAction
	for _, m := range b.log {
		if m.State == api.MessageQueued {
			out = append(out, boardAction{"d", "Deliver", &api.Command{Op: api.OpDeliverMessage, Args: map[string]string{api.ArgMessage: m.ID}}})
			break
		}
	}
	if len(b.paused) > 0 {
		c := b.paused[len(b.paused)-1]
		out = append(out, boardAction{"r", "Resume", &api.Command{Op: api.OpResumeChain, Args: map[string]string{api.ArgChain: c.ID}}})
	}
	return out
}

// Command returns the command the user chose on the board, if any. The
// session sends it when the board closes with Enter-like acceptance.
func (b *Board) Command() (*api.Command, bool) { return b.cmd, b.cmd != nil }
