package editor

// motion calculates the destination without changing the buffer.
func (b *Buffer) motion(key string, count int, explicit bool) (int, bool) {
	i := b.pos
	switch key {
	case "gg", "G":
		if key == "G" && !explicit {
			return b.start(max(0, len(b.data)-1)), true
		}
		i = 0
		for range count - 1 {
			end := b.end(i)
			if end == len(b.data) {
				break
			}
			i = end + 1
		}
		return i, true
	case "j", "down", "k", "up":
		col := i - b.start(i)
		for range count {
			old := i
			if key == "j" || key == "down" {
				end := b.end(i)
				if end == len(b.data) {
					break
				}
				i = end + 1
			} else {
				if b.start(i) == 0 {
					break
				}
				i = b.start(b.start(i) - 1)
			}
			i = min(i+col, b.last(i))
			if old == i {
				break
			}
		}
		return i, true
	case "h", "left":
		return max(b.start(i), i-count), true
	case "l", "right":
		return min(b.last(i), i+count), true
	case "0":
		return b.start(i), true
	case "$":
		return b.last(i), true
	case "w", "e", "b":
		for range count {
			old := i
			switch key {
			case "w":
				if i < len(b.data) {
					c := class(b.data[i])
					for i < len(b.data) && class(b.data[i]) == c {
						i++
					}
				}
				for i < len(b.data) && class(b.data[i]) == 0 {
					i++
				}
			case "b":
				if i > 0 {
					i--
				}
				for i > 0 && class(b.data[i]) == 0 {
					i--
				}
				for i > 0 && class(b.data[i-1]) == class(b.data[i]) {
					i--
				}
			case "e":
				if i+1 < len(b.data) {
					i++
				}
				for i < len(b.data) && class(b.data[i]) == 0 {
					i++
				}
				for i+1 < len(b.data) && class(b.data[i+1]) == class(b.data[i]) {
					i++
				}
			}
			if old == i {
				break
			}
		}
		return i, true
	}
	return i, false
}
