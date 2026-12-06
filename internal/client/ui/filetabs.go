package ui

import (
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/emmyfong/snow/internal/client/theme"
)

// FileTab is a tab's title and preview style.
type FileTab struct {
	Title   string
	Preview bool
}

// FileTabsOptions describes a viewer tab row.
type FileTabsOptions struct {
	Width  int
	Tabs   []FileTab
	Active int
}

// FileTabsRow draws the viewer's tabs and returns the visible select and
// close targets. It keeps the shown tab in view when the row overflows.
func FileTabsRow(th theme.Theme, o FileTabsOptions) (string, []TopBarSpan) {
	if o.Width <= 0 || len(o.Tabs) == 0 {
		return "", nil
	}
	active := min(max(o.Active, 0), len(o.Tabs)-1)
	bar := lipgloss.NewStyle().Foreground(th.BarFG).Background(th.BarBG)
	sep, closeMark := th.Glyphs.Vertical, th.Glyphs.Close
	closePart := " " + closeMark + " "
	sepWidth, closeWidth := ansi.StringWidth(sep), ansi.StringWidth(closePart)
	labels := make([]string, len(o.Tabs))
	width := closeWidth + (len(o.Tabs)-1)*sepWidth
	for i, tab := range o.Tabs {
		labels[i] = " " + PlainLine(tab.Title)
		if i != active {
			labels[i] += " "
		}
		width += ansi.StringWidth(labels[i])
	}
	first, end := 0, len(labels)
	overflow := ""
	for width+ansi.StringWidth(overflow) > o.Width && end-first > 1 {
		if end > active+1 {
			end--
			width -= sepWidth + ansi.StringWidth(labels[end])
		} else {
			width -= sepWidth + ansi.StringWidth(labels[first])
			first++
		}
		overflow = " +" + strconv.Itoa(len(labels)-(end-first)) + " "
	}
	if end-first == 1 && width+ansi.StringWidth(overflow) > o.Width {
		if closeWidth+ansi.StringWidth(overflow) >= o.Width {
			overflow = ""
		}
		if closeWidth >= o.Width {
			closePart = ansi.Truncate(closeMark, o.Width, "")
			closeWidth = ansi.StringWidth(closePart)
		}
		room := o.Width - closeWidth - ansi.StringWidth(overflow)
		labels[active] = ansi.Truncate(labels[active], room, "")
	}
	var out strings.Builder
	var spans []TopBarSpan
	x := 0
	write := func(text string, style lipgloss.Style, kind string, index int) {
		w := ansi.StringWidth(text)
		if w == 0 {
			return
		}
		out.WriteString(style.Render(text))
		if kind != "" {
			spans = append(spans, TopBarSpan{Kind: kind, X: x, W: w, Index: index})
		}
		x += w
	}
	for i := first; i < end; i++ {
		if i > first {
			write(sep, bar, "", 0)
		}
		style := tabStyle(th, Tab{Active: i == active}, bar)
		write(labels[i], style.Italic(o.Tabs[i].Preview), TopBarTab, i)
		if i == active {
			write(closePart, style, TopBarTabClose, i)
		}
	}
	write(overflow, bar, "", 0)
	write(strings.Repeat(" ", o.Width-x), bar, "", 0)
	return out.String(), spans
}
