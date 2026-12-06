package server

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/emmyfong/snow/pkg/api"
)

func TestViewerOpenShowsExistingTab(t *testing.T) {
	p := tabTestPane()
	openTestTab(t, p, "a.txt", false)
	openTestTab(t, p, "b.txt", true)
	openTestTab(t, p, "a.txt", true)
	want := []api.ViewerTab{{Path: "a.txt"}, {Path: "b.txt", Preview: true}}
	if !reflect.DeepEqual(p.tabs, want) || p.active != 0 || p.state.Path != "a.txt" {
		t.Fatalf("tabs %+v, shown path %q, index %d", p.tabs, p.state.Path, p.active)
	}
}

func TestViewerCloseTab(t *testing.T) {
	tests := []struct {
		name          string
		active, close int
		initial       []api.ViewerTab
		want          string
	}{
		{name: "active", active: 1, close: 1, want: "a"},
		{name: "first", close: 0, want: "b"},
		{name: "left", active: 2, close: 0, want: "c"},
		{name: "right", active: 1, close: 2, want: "b"},
		{name: "last", initial: []api.ViewerTab{{Path: "a"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := tabTestPane()
			p.tabs = tt.initial
			if p.tabs == nil {
				p.tabs = []api.ViewerTab{{Path: "a"}, {Path: "b"}, {Path: "c"}}
			}
			p.active, p.state.Path = tt.active, p.tabs[tt.active].Path
			count := len(p.tabs)
			if err := p.Act(api.ViewerActCloseTab, map[string]string{api.ArgViewerTab: fmt.Sprint(tt.close)}); err != nil {
				t.Fatal(err)
			}
			st := p.State().(*api.ViewerState)
			if len(st.Tabs) != count-1 || st.Path != tt.want || st.Validate() != nil {
				t.Fatalf("closed tab %d: %+v", tt.close, st)
			}
			if len(st.Tabs) > 0 && st.Tabs[st.Active].Path != tt.want {
				t.Fatalf("shown tab %+v, want %q", st.Tabs[st.Active], tt.want)
			}
		})
	}
}

func TestViewerTabCap(t *testing.T) {
	p := tabTestPane()
	for i := range api.MaxViewerTabs {
		openTestTab(t, p, fmt.Sprintf("file-%d", i), false)
	}
	openTestTab(t, p, "file-0", false)
	openTestTab(t, p, "new.txt", false)
	if len(p.tabs) != api.MaxViewerTabs || p.tabs[0].Path != "file-0" || p.tabs[1].Path != "file-2" ||
		p.state.Path != "new.txt" {
		t.Fatalf("tabs %+v, shown path %q", p.tabs, p.state.Path)
	}
}

func TestViewerKeepTab(t *testing.T) {
	for _, kind := range []string{"action", "open"} {
		t.Run(kind, func(t *testing.T) {
			p := tabTestPane()
			openTestTab(t, p, "first.txt", true)
			if kind == "action" {
				if err := p.Act(api.ViewerActKeepTab, map[string]string{api.ArgViewerTab: "0"}); err != nil {
					t.Fatal(err)
				}
			} else {
				openTestTab(t, p, "first.txt", false)
			}
			openTestTab(t, p, "second.txt", true)
			want := []api.ViewerTab{{Path: "first.txt"}, {Path: "second.txt", Preview: true}}
			if !reflect.DeepEqual(p.tabs, want) {
				t.Fatalf("tabs %+v, want %+v", p.tabs, want)
			}
		})
	}
}
func tabTestPane() *viewerPane {
	return &viewerPane{jobs: make(chan viewerJob, 1)}
}

func openTestTab(t *testing.T, p *viewerPane, path string, preview bool) {
	t.Helper()
	if err := p.open(path, 0, preview); err != nil {
		t.Fatal(err)
	}
	<-p.jobs
}
