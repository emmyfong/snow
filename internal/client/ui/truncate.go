package ui

import "github.com/charmbracelet/x/ansi"

// TruncateMiddle keeps the start and end of s when it is wider than width.
// The ellipsis takes one cell. Wide characters and ANSI sequences stay intact.
func TruncateMiddle(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if ansi.StringWidth(s) <= width {
		return s
	}
	if width == 1 {
		return "…"
	}

	leftWidth := width / 3
	if leftWidth == 0 {
		leftWidth = 1
	}
	left := ansi.Truncate(s, leftWidth, "")
	if left == "" && width >= 4 {
		left = ansi.Truncate(s, 2, "")
	}
	remaining := width - ansi.StringWidth(left) - 1
	if remaining <= 0 {
		return left + "…"
	}
	right := ansi.TruncateLeft(s, ansi.StringWidth(s)-remaining, "")
	return left + "…" + right
}
