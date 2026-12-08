package ui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/emmyfong/snow/internal/client/theme"
)

// DropZoneOptions describes the size and label of a drop preview.
type DropZoneOptions struct {
	Width, Height int
	Label         string
}

// DropZone paints exactly Width by Height cells, or returns an empty string
// when there is no area. The label is centered and clipped to fit.
func DropZone(th theme.Theme, o DropZoneOptions) string {
	if o.Width <= 0 || o.Height <= 0 {
		return ""
	}
	style := lipgloss.NewStyle().Background(th.DropZone).Foreground(th.DropZoneFG)
	if th.DropZone == nil && o.Width >= 4 && o.Height >= 3 {
		return dropZoneFrame(th, o)
	}
	label := ansi.Truncate(PlainLine(o.Label), o.Width, "…")
	padding := o.Width - ansi.StringWidth(label)
	line := strings.Repeat(" ", padding/2) + label + strings.Repeat(" ", padding-padding/2)
	fill := style.Render(strings.Repeat(" ", o.Width))
	middle := o.Height / 2
	rows := make([]string, o.Height)
	for i := range rows {
		rows[i] = fill
	}
	rows[middle] = style.Bold(true).Render(line)
	return strings.Join(rows, "\n")
}

func dropZoneFrame(th theme.Theme, o DropZoneOptions) string {
	rows := make([]string, o.Height-2)
	width := o.Width - 2
	label := ansi.Truncate(PlainLine(o.Label), width, "…")
	offset := (width - ansi.StringWidth(label)) / 2
	rows[o.Height/2-1] = strings.Repeat(" ", offset) + lipgloss.NewStyle().Bold(true).Render(label)
	return frameIn(th, nil, "", rows, o.Width)
}

// DropPointer draws the marker beside the pointer during a pane drag.
func DropPointer(th theme.Theme) string {
	return lipgloss.NewStyle().Bold(true).Reverse(true).Render(th.Glyphs.MovePointer)
}
