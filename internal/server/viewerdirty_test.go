package server

import (
	"fmt"
	"github.com/emmyfong/snow/pkg/api"
	"testing"
)

func TestTabCapSkipsDirty(t *testing.T) {
	v := &viewerPane{jobs: make(chan viewerJob, 1), active: 2}
	for i := range api.MaxViewerTabs {
		v.tabs = append(v.tabs, api.ViewerTab{Path: fmt.Sprint(i)})
	}
	first, second := new(client), new(client)
	mark := map[string]string{api.ArgViewerTab: "0", api.ArgPath: "0", "dirty": "true"}
	for _, c := range []*client{first, second} {
		if err := v.markDirty(c, mark); err != nil {
			t.Fatal(err)
		}
	}
	mark["dirty"] = "false"
	if err := v.markDirty(first, mark); err != nil {
		t.Fatal(err)
	}
	if !v.tabs[0].Dirty {
		t.Fatal("one client cleared another client's mark")
	}
	if err := v.open("new", 0, false); err != nil {
		t.Fatal(err)
	}
	if v.tabs[0].Path != "0" || v.tabs[1].Path != "2" {
		t.Fatalf("evicted wrong tab: %+v", v.tabs[:2])
	}
}
