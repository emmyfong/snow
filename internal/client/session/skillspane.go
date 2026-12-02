package session

import (
	tea "charm.land/bubbletea/v2"
	"github.com/emmyfong/snow/internal/client/skills"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/pkg/api"
)

// skillsPane fits a skills pane to ownPane.
type skillsPane struct {
	*skills.Model
	rev *uint64 // the newest state revision shown
}

func newSkillsPane(id int, th theme.Theme) skillsPane {
	return skillsPane{Model: skills.New(id, th), rev: new(uint64)}
}

// Feed shows a newer state of the pane. A state this client cannot read
// shows as the pane's error, so the user sees why nothing changes.
func (g skillsPane) Feed(msg api.Message) {
	s, ok := msg.(*api.SidePaneState)
	if !ok || s.Rev < *g.rev {
		return
	}
	*g.rev = s.Rev
	var st api.SkillsState
	if err := api.DecodeSideState(s, &st); err != nil {
		st = api.SkillsState{Notice: "This Snow cannot read the skills pane's state: " + err.Error()}
	}
	g.SetState(st)
}

func (g skillsPane) Key(k tea.Key) (api.Message, string) { return g.result(g.Model.Key(k)) }

func (g skillsPane) Click(x, y int) (api.Message, string) { return g.result(g.Model.Click(x, y)) }

func (g skillsPane) Animating() bool { return false }

func (g skillsPane) Tick() {}

// result returns the pane's message. Its notes stay in its own status row.
func (g skillsPane) result(msg api.Message) (api.Message, string) { return msg, "" }

func (g skillsPane) prepareClick(x, y int) func() (api.Message, string) {
	click := g.Model.PrepareClick(x, y)
	return func() (api.Message, string) { return g.result(click()) }
}
