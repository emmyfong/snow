package files

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/emmyfong/snow/pkg/api"
)

func TestFilesHeaderCutMark(t *testing.T) {
	for _, tc := range []struct {
		name, folder, want string
		width              int
		loading            bool
	}{
		{name: "long folder", folder: "abcdefghijk", width: 10, want: " abcdefgh…"},
		{name: "loading folder", folder: "abcdefghijk", width: 10, loading: true, want: " abcdefgh…"},
		{name: "exact fit", folder: "abcdef", width: 7, want: " abcdef"},
		{name: "wide folder", folder: "界界界", width: 6, want: " 界界…"},
		{name: "one cell", folder: "long", width: 1, want: "…"},
		{name: "two cells", folder: "long", width: 2, want: " …"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := model(api.FilesState{Folder: "/home/u/" + tc.folder, Loading: tc.loading}, tc.width, 4)
			if got := ansi.Strip(m.View()[0]); got != tc.want {
				t.Errorf("header = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestFilesErrorCutMark(t *testing.T) {
	for _, tc := range []struct {
		name, text, want string
		width            int
	}{
		{name: "long error", text: "abcdefghijk", width: 10, want: " abcdefgh…"},
		{name: "exact fit", text: "abcdef", width: 7, want: " abcdef"},
		{name: "wide error", text: "界界界", width: 6, want: " 界界…"},
		{name: "one cell", text: "long", width: 1, want: "…"},
		{name: "two cells", text: "long", width: 2, want: " …"},
	} {
		for _, populated := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/populated=%t", tc.name, populated), func(t *testing.T) {
				st := api.FilesState{Error: tc.text}
				y := 1
				if populated {
					st = tree()
					st.Error = tc.text
					y = 2
				}
				m := model(st, tc.width, 4)
				if got := ansi.Strip(m.View()[y]); got != tc.want {
					t.Errorf("error row = %q, want %q", got, tc.want)
				}
			})
		}
	}
}

func TestFilesHeaderAndErrorWidths(t *testing.T) {
	st := tree()
	st.Folder = "/home/u/" + strings.Repeat("界", 40)
	st.Error = strings.Repeat("界", 40)
	for width := 1; width <= 20; width++ {
		for _, loading := range []bool{false, true} {
			st.Loading = loading
			m := model(st, width, 4)
			for _, line := range []string{m.header(), m.errorRow(st.Error)} {
				if got := ansi.StringWidth(line); got > width {
					t.Errorf("row = %q spans %d cells, want at most %d", line, got, width)
				}
			}
		}
	}
}

func clippedState() api.FilesState {
	st := tree()
	st.Folder = "/home/u/" + strings.Repeat("long-folder-界-", 12) + "snow"
	st.Error = "open /home/u/" + strings.Repeat("long-folder-", 15) + "/output: permission denied"
	return st
}

func TestFilesHeaderAndErrorGolden(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {120, 40}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			m := model(clippedState(), size[0], size[1])
			golden.RequireEqual(t, strings.Join(m.View(), "\n"))
		})
	}
}
