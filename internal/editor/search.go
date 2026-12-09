package editor

import "slices"

// Search moves to the next literal match and reports whether it wrapped.
func (b *Buffer) Search(query string, backwards bool) (found, wrapped bool) {
	needle := []rune(query)
	if len(needle) == 0 || len(needle) > len(b.data) {
		return false, false
	}
	start := b.pos
	for step := 1; step <= len(b.data); step++ {
		i := start + step
		if backwards {
			i = start - step
		}
		if i < 0 || i >= len(b.data) {
			wrapped = true
			i = (i%len(b.data) + len(b.data)) % len(b.data)
		}
		if i+len(needle) <= len(b.data) && slices.Equal(b.data[i:i+len(needle)], needle) {
			b.pos = i
			return true, wrapped
		}
	}
	return false, false
}
