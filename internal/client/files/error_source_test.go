package files

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/emmyfong/snow/pkg/api"
)

func TestFilesEmptyErrorSource(t *testing.T) {
	for _, tc := range []struct {
		name, reason string
		read         bool
	}{
		{name: "Git failure", reason: "git status: index file corrupt"},
		{name: "action failure", reason: "the root folder stays open"},
		{name: "read failure", reason: "open /home/u/proj: permission denied", read: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wire, err := json.Marshal(map[string]any{"folder": "/home/u/proj", "error": tc.reason, "read_error": tc.read})
			if err != nil {
				t.Fatal(err)
			}
			var st api.FilesState
			if err := json.Unmarshal(wire, &st); err != nil {
				t.Fatal(err)
			}
			view := ansi.Strip(strings.Join(model(st, 80, 24).View(), "\n"))
			if got := strings.Contains(view, "Snow cannot read this folder."); got != tc.read {
				t.Errorf("read-failure title present = %t, want %t: %q", got, tc.read, view)
			}
			if !strings.Contains(view, tc.reason) {
				t.Errorf("view does not preserve error text %q: %q", tc.reason, view)
			}
		})
	}
}

func TestFilesOtherErrorsGolden(t *testing.T) {
	for _, tc := range []struct{ name, reason string }{
		{name: "Git", reason: "git status: index file corrupt"},
		{name: "action", reason: "the root folder stays open"},
	} {
		for _, size := range [][2]int{{80, 24}, {120, 40}} {
			t.Run(fmt.Sprintf("%s_%dx%d", tc.name, size[0], size[1]), func(t *testing.T) {
				m := model(api.FilesState{Folder: "/home/u/proj", Error: tc.reason}, size[0], size[1])
				golden.RequireEqual(t, strings.Join(m.View(), "\n"))
			})
		}
	}
}
