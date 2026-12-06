package mouse

import "time"

// DoubleClick matches two consecutive clicks on the same item.
type DoubleClick struct {
	item string
	at   time.Time
}

// Press records a click. A second click within 500 ms completes the pair.
func (d *DoubleClick) Press(item string, now time.Time) bool {
	elapsed := now.Sub(d.at)
	if item != "" && item == d.item && elapsed >= 0 && elapsed <= 500*time.Millisecond {
		d.Reset()
		return true
	}
	d.item, d.at = item, now
	return false
}

// Reset forgets the first click of an incomplete pair.
func (d *DoubleClick) Reset() { *d = DoubleClick{} }
