package editor

import (
	"slices"
	"strings"
	"unicode"
)

// Key applies a printable key or a named control such as esc, enter or ctrl+r.
func (b *Buffer) Key(key string) {
	if b.mode == Insert {
		b.insertKey(key)
		return
	}
	if key == "esc" {
		b.normal()
		b.operator = ""
		b.count = 0
		b.prefixG = false
		return
	}
	if len(key) == 1 && key[0] >= '0' && key[0] <= '9' && (key != "0" || b.count > 0) {
		b.count = min(100000, b.count*10+int(key[0]-'0'))
		return
	}
	if key == "g" && !b.prefixG {
		b.prefixG = true
		return
	}
	if b.prefixG {
		b.prefixG = false
		if key != "g" {
			b.operator = ""
			b.count = 0
			return
		}
		key = "gg"
	}
	explicit := b.count > 0
	count := max(1, b.count)
	b.count = 0
	if b.operator != "" {
		op := b.operator
		b.operator = ""
		count = min(100000, count*b.opCount)
		b.operate(op, key, count, explicit || b.opCount > 1)
		return
	}
	if dest, ok := b.motion(key, count, explicit); ok {
		b.pos = dest
		b.pos = min(b.pos, b.last(b.pos))
		return
	}
	if lo, hi, ok := b.Selection(); ok && (key == "x" || key == "d" || key == "y" || key == "c") {
		b.applyRange(key, lo, hi, b.mode == VisualLine)
		return
	}
	switch key {
	case "v", "V":
		mode := Visual
		if key == "V" {
			mode = VisualLine
		}
		if mode == b.mode {
			b.normal()
		} else {
			b.anchor = b.pos
			b.mode = mode
		}
	case "d", "c", "y":
		b.operator = key
		b.opCount = count
	case "x":
		b.applyRange(key, b.pos, min(b.pos+count, b.end(b.pos)), false)
	case "i", "a", "I", "A", "O", "o":
		b.before = b.snapshot()
		b.mode = Insert
		switch key {
		case "a":
			b.pos = min(b.pos+1, b.end(b.pos))
		case "A":
			b.pos = b.end(b.pos)
		case "I":
			b.pos = b.start(b.pos)
			for b.pos < b.end(b.pos) && unicode.IsSpace(b.data[b.pos]) {
				b.pos++
			}
		case "o":
			b.pos = b.end(b.pos)
			b.Paste("\n")
		case "O":
			b.pos = b.start(b.pos)
			b.Paste("\n")
			b.pos--
		}
	case "u":
		b.restore(&b.undo, &b.redo)
	case "ctrl+r":
		b.restore(&b.redo, &b.undo)
	case "p", "P":
		b.put(key, count)
	}
}
func (b *Buffer) insertKey(key string) {
	switch key {
	case "esc":
		if b.pos > b.start(b.pos) {
			b.pos--
		}
		b.normal()
		b.record(b.before)
		b.before = revision{}
	case "enter":
		b.Paste("\n")
	case "backspace":
		if b.pos > 0 {
			b.data = slices.Delete(b.data, b.pos-1, b.pos)
			b.pos--
		}
	case "left":
		b.pos = max(b.start(b.pos), b.pos-1)
	case "right":
		b.pos = min(b.end(b.pos), b.pos+1)
	case "up", "down":
		b.pos, _ = b.motion(key, 1, false)
	default:
		if len([]rune(key)) == 1 {
			b.Paste(key)
		}
	}
}
func (b *Buffer) operate(op, key string, count int, explicit bool) {
	if key == op {
		dest, _ := b.motion("j", count-1, true)
		b.applyRange(op, b.start(b.pos), min(len(b.data), b.end(dest)+1), true)
		return
	}
	if op == "c" && key == "w" && b.pos < len(b.data) && class(b.data[b.pos]) != 0 {
		key = "e"
	}
	dest, ok := b.motion(key, count, explicit)
	if !ok {
		return
	}
	lo, hi := min(b.pos, dest), max(b.pos, dest)
	switch key {
	case "j", "k", "gg", "G", "up", "down":
		b.applyRange(op, b.start(lo), min(len(b.data), b.end(hi)+1), true)
		return
	case "$", "e":
		hi = min(len(b.data), hi+1)
	}
	b.applyRange(op, lo, hi, false)
}
func (b *Buffer) applyRange(op string, lo, hi int, line bool) {
	if hi <= lo {
		return
	}
	old := b.snapshot()
	b.register = string(b.data[lo:hi])
	b.lineRegister = line
	if op != "y" {
		if line && hi == len(b.data) && lo > 0 && b.data[hi-1] != '\n' && op != "c" {
			lo--
		}
		b.data = slices.Delete(b.data, lo, hi)
		if line && op == "c" && lo < len(b.data) {
			b.data = slices.Insert(b.data, lo, '\n')
		}
	}
	b.pos = lo
	b.normal()
	if op == "c" {
		b.mode = Insert
		b.pos = lo
		b.before = old
	} else {
		b.record(old)
	}
}
func (b *Buffer) put(key string, count int) {
	if b.register == "" {
		return
	}
	old := b.snapshot()
	at := b.pos
	text := b.register
	if b.lineRegister {
		text = strings.TrimSuffix(text, "\n") + "\n"
		at = b.start(at)
		if key == "p" {
			at = b.end(b.pos)
			if at < len(b.data) {
				at++
			} else {
				b.data = append(b.data, '\n')
				at++
			}
		}
	} else if key == "p" {
		at = min(at+1, b.end(at))
	}
	// Bound count expansion to the maximum editable file size.
	count = min(count, (512<<10)/max(1, len(text)))
	if count == 0 {
		return
	}
	runes := []rune(strings.Repeat(text, count))
	b.data = slices.Insert(b.data, at, runes...)
	b.pos = at
	if !b.lineRegister {
		b.pos += len(runes) - 1
	}
	b.normal()
	b.record(old)
}
