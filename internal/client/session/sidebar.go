package session

import (
	"github.com/emmyfong/snow/internal/client/sidebar"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/pkg/api"
)

type sidebarPane struct {
	*sidebar.Model
	rev uint64
}

func newSidebarPane(id int, th theme.Theme) *sidebarPane {
	return &sidebarPane{Model: sidebar.New(id, th)}
}

func (p *sidebarPane) Feed(msg api.Message) {
	s, ok := msg.(*api.SidePaneState)
	if !ok || s.Rev < p.rev {
		return
	}
	p.rev = s.Rev
	var st api.SidebarState
	if err := api.DecodeSideState(s, &st); err != nil {
		st = api.SidebarState{View: api.PaneFiles, Files: &api.FilesState{
			Error: "This Snow cannot read the sidebar's state: " + err.Error(), ReadError: true,
		}}
	}
	p.SetState(st)
}

func (p *sidebarPane) prepareClick(x, y int) func() (api.Message, string) {
	return p.PrepareClick(x, y)
}

func (*sidebarPane) Animating() bool { return false }

func (*sidebarPane) Tick() {}
