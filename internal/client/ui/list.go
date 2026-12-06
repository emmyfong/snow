package ui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/emmyfong/snow/internal/client/theme"
)

// ListItem is one row of a List: its cells, left to right, or a heading
// that starts a group.
type ListItem struct {
	Cols []string
	// Detail is extra muted text under the row, one paragraph per string.
	// It wraps to the width, and a click on it selects the item.
	Detail []string
	// Heading draws the row as a muted section title, with no columns and
	// no selection mark. It comes before the first item of its group.
	Heading string
	// Alert is a short note at the row's right end in the prompt colors,
	// such as "needs you". The columns are cut to keep it; it is dropped
	// only when the row is too narrow for it.
	Alert string
}

// ListOptions configures List.
type ListOptions struct {
	Items    []ListItem
	Selected int // index of the highlighted row; out of range means none
	Width    int
	Height   int // rows shown; 0 shows them all
	// MaxItems caps how many items are shown, even when Height has room
	// for more. 0 shows every item that fits.
	MaxItems int
	// Clip is drawn at the end of a row that is cut to fit, for example "…".
	// Empty cuts without a mark.
	Clip string
}

// listGap separates the columns of a List.
const listGap = 3

// List draws rows exactly Width cells wide, with columns aligned. The
// selected row is marked and highlighted. With a Height, it shows that many
// rows, scrolled so the selection is visible.
func List(th theme.Theme, o ListOptions) string {
	view, _ := ListRows(th, o)
	return view
}

// ListRows draws what List draws and also returns the index in o.Items of
// the item on each row, so a click can find the row it landed on. A heading
// is an item too; its index points at the heading.
func ListRows(th theme.Theme, o ListOptions) (view string, rows []int) {
	if o.Width <= 0 || len(o.Items) == 0 {
		return "", nil
	}
	g := th.Glyphs
	var widths []int
	for _, it := range o.Items {
		if it.Heading != "" {
			continue
		}
		for i, c := range it.Cols {
			if i >= len(widths) {
				widths = append(widths, 0)
			}
			widths[i] = max(widths[i], ansi.StringWidth(c))
		}
	}
	blank := strings.Repeat(" ", ansi.StringWidth(g.Pointer))
	// One cell stays free on the right, so detail text never touches the frame.
	detailWidth := max(o.Width-ansi.StringWidth(g.Pointer)-1, 1)
	heights := make([]int, len(o.Items))
	details := make([][]string, len(o.Items))
	for i, it := range o.Items {
		heights[i] = 1
		for _, para := range it.Detail {
			details[i] = append(details[i], strings.Split(ansi.Wrap(para, detailWidth, ""), "\n")...)
		}
		// One item must fit the height, so its own detail is cut first.
		if o.Height > 0 && len(details[i]) > o.Height-1 {
			details[i] = details[i][:max(o.Height-1, 0)]
		}
		heights[i] += len(details[i])
	}
	first, last := listWindow(heights, o.Selected, o.Height, o.MaxItems)
	selected := lipgloss.NewStyle().Foreground(th.SelectionFG).Background(th.Selection).Bold(true)
	alertStyle := lipgloss.NewStyle().Foreground(th.PromptFG).Background(th.PromptBG).Bold(true)
	muted := lipgloss.NewStyle().Foreground(th.Muted)
	lines := make([]string, 0, last-first)
	rows = make([]int, 0, last-first)
	for i := first; i < last; i++ {
		it := o.Items[i]
		if it.Heading != "" {
			row := ansi.Truncate(blank+muted.Render(it.Heading), o.Width, "")
			row += strings.Repeat(" ", o.Width-ansi.StringWidth(row))
			lines = append(lines, row)
			rows = append(rows, i)
			continue
		}
		row := blank
		if i == o.Selected {
			row = g.Pointer
		}
		for j, c := range it.Cols {
			if j > 0 {
				row += strings.Repeat(" ", listGap)
			}
			row += c
			if j < len(it.Cols)-1 {
				row += strings.Repeat(" ", widths[j]-ansi.StringWidth(c))
			}
		}
		alert := ""
		if it.Alert != "" {
			alert = " " + it.Alert + " "
			if ansi.StringWidth(alert)+ansi.StringWidth(g.Pointer)+1 > o.Width {
				alert = ""
			}
		}
		room := o.Width - ansi.StringWidth(alert)
		if alert != "" {
			room-- // a cell between the columns and the alert
		}
		row = ansi.Truncate(row, room, o.Clip)
		row += strings.Repeat(" ", o.Width-ansi.StringWidth(alert)-ansi.StringWidth(row))
		if i == o.Selected {
			row = selected.Render(row)
		}
		if alert != "" {
			row += alertStyle.Render(alert)
		}
		lines = append(lines, row)
		rows = append(rows, i)
		for _, text := range details[i] {
			line := ansi.Truncate(blank+muted.Render(text), o.Width, o.Clip)
			line += strings.Repeat(" ", o.Width-ansi.StringWidth(line))
			lines = append(lines, line)
			rows = append(rows, i)
		}
	}
	return strings.Join(lines, "\n"), rows
}

// listWindow picks the first and last items to draw, keeping the selected
// item visible within height lines and maxItems items. Detail lines count
// toward the height.
func listWindow(heights []int, selected, height, maxItems int) (first, last int) {
	n := len(heights)
	if n == 0 {
		return 0, 0
	}
	selected = min(max(selected, 0), n-1)
	limit := n
	if maxItems > 0 && maxItems < limit {
		limit = maxItems
	}
	if height <= 0 && limit == n {
		return 0, n
	}
	first, last = selected, selected+1
	items, lines := 1, heights[selected]
	for first > 0 && items < limit && (height <= 0 || lines+heights[first-1] <= height) {
		first--
		items++
		lines += heights[first]
	}
	for last < n && items < limit && (height <= 0 || lines+heights[last] <= height) {
		lines += heights[last]
		last++
		items++
	}
	return first, last
}

// ListWindow returns the first and last item indexes List shows for a list
// of n items with selection selected and room for height rows. It is shared
// with a screen that maps its clicks to rows.
func ListWindow(n, selected, height int) (first, last int) {
	first, last = 0, n
	if height > 0 && height < n {
		first = min(max(selected-height+1, 0), n-height)
		last = first + height
	}
	return first, last
}
