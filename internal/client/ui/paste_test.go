package ui

import "testing"

func TestPasteLine(t *testing.T) {
	for _, tt := range []struct{ text, want string }{
		{"one\r\ntwo\rthree\nfour", "one two three four"},
		{"界\tname\n", "界    name "},
		{"\x1b[31mred\x1b[0m\x00\x07\x1b[2J", "red"},
		{"", ""},
	} {
		if got := PasteLine(tt.text); got != tt.want {
			t.Errorf("PasteLine(%q) = %q, want %q", tt.text, got, tt.want)
		}
	}
}
