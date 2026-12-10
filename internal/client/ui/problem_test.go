package ui

import (
	"errors"
	"testing"
)

func TestProblemRemovesRepeat(t *testing.T) {
	for _, tt := range []struct{ problem, message, want string }{
		{"open file", "open file: open file: x", "open file: x"},
		{"Open file", "open file: permission denied", "Open file: permission denied"},
		{"save config", "disk full", "save config: disk full"},
		{"", "open file: open file: x", "open file: x"},
		{"problem", "", "problem"},
	} {
		var err error
		if tt.message != "" {
			err = errors.New(tt.message)
		}
		if got := Problem(tt.problem, err); got != tt.want {
			t.Errorf("Problem(%q, %q) = %q, want %q", tt.problem, tt.message, got, tt.want)
		}
	}
}
