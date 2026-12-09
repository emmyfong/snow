// Package editor implements the viewer's modal text buffer.
package editor

import (
	"slices"
	"strings"
	"unicode"
)

// Mode describes how the buffer interprets the next key.
type Mode string

const (
	// Normal moves the cursor or starts an editing command.
	Normal Mode = "NORMAL"
	// Insert accepts text at the cursor.
	Insert Mode = "INSERT"
	// Visual selects a character range.
	Visual Mode = "VISUAL"
	// VisualLine selects whole lines.
	VisualLine Mode = "VISUAL LINE"
)

type revision struct {
	text string
	pos  int
}

// Buffer holds a file revision, its local changes and modal state.
type Buffer struct {
	data                        []rune
	pos, anchor, count, opCount int
	mode                        Mode
	saved, register, operator   string
	lineRegister, prefixG       bool
	undo, redo                  []revision
	before                      revision
}

// New returns a normal-mode buffer at the start of text.
func New(text string) *Buffer { return &Buffer{data: []rune(text), saved: text, mode: Normal} }

// Text returns the full buffer with LF line endings.
func (b *Buffer) Text() string { return string(b.data) }

// Mode returns the current editing mode.
func (b *Buffer) Mode() Mode { return b.mode }

// Dirty reports whether the text differs from the last acknowledged save.
func (b *Buffer) Dirty() bool { return b.Text() != b.saved }

// MarkSaved records the acknowledged revision, preserving any later edits.
func (b *Buffer) MarkSaved(text string) { b.saved = text }

// Position returns the zero-based line and rune column.
func (b *Buffer) Position() (row, col int) {
	for _, r := range b.data[:b.pos] {
		if r == '\n' {
			row++
			col = 0
		} else {
			col++
		}
	}
	return
}

// Selection returns the half-open selected rune offsets.
func (b *Buffer) Selection() (lo, hi int, ok bool) {
	if b.mode != Visual && b.mode != VisualLine {
		return 0, 0, false
	}
	lo, hi = min(b.anchor, b.pos), max(b.anchor, b.pos)
	if b.mode == VisualLine {
		return b.start(lo), min(len(b.data), b.end(hi)+1), true
	}
	return lo, min(len(b.data), hi+1), true
}
func (b *Buffer) start(i int) int {
	for i > 0 && b.data[i-1] != '\n' {
		i--
	}
	return i
}
func (b *Buffer) end(i int) int {
	for i < len(b.data) && b.data[i] != '\n' {
		i++
	}
	return i
}
func (b *Buffer) last(i int) int     { return max(b.start(i), b.end(i)-1) }
func (b *Buffer) normal()            { b.mode = Normal; b.pos = min(b.pos, b.last(b.pos)) }
func (b *Buffer) snapshot() revision { return revision{b.Text(), b.pos} }
func (b *Buffer) record(old revision) {
	if old.text == b.Text() {
		return
	}
	b.undo = append(b.undo, old)
	if len(b.undo) > 1000 {
		b.undo = slices.Delete(b.undo, 0, 1)
	}
	b.redo = nil
}
func (b *Buffer) restore(from, to *[]revision) {
	if len(*from) == 0 {
		return
	}
	*to = append(*to, b.snapshot())
	last := len(*from) - 1
	r := (*from)[last]
	*from = slices.Delete(*from, last, last+1)
	b.data = []rune(r.text)
	b.pos = r.pos
	b.normal()
}

// Paste inserts text only during insert mode.
func (b *Buffer) Paste(text string) {
	if b.mode != Insert {
		return
	}
	rs := []rune(strings.ReplaceAll(text, "\r\n", "\n"))
	b.data = slices.Insert(b.data, b.pos, rs...)
	b.pos += len(rs)
}
func class(r rune) int {
	if unicode.IsSpace(r) {
		return 0
	}
	if r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) {
		return 1
	}
	return 2
}
