package server

import (
	"github.com/emmyfong/snow/internal/clauderuntime"
	"github.com/emmyfong/snow/pkg/api"
	"strings"
	"testing"
)

func TestSkillControlScope(t *testing.T) {
	p := &skillsPane{state: api.SkillsState{Scope: "project", Applies: skillsApplies}}
	st := p.State().(*api.SkillsState)
	if st.Scope != "project" || !strings.Contains(st.Applies, "existing conversation") {
		t.Fatalf("scope: %+v", st)
	}
}
func TestUnsupportedSkillToggle(t *testing.T) {
	p := &skillsPane{}
	if err := p.Act("toggle", map[string]string{"name": "demo", "on": "true"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p.state.Notice, "no verified") {
		t.Fatalf("state %+v", p.state)
	}
}
func TestSkillStateJoin(t *testing.T) {
	for _, tt := range []struct {
		name    string
		runtime []clauderuntime.Skill
		want    string
	}{
		{"missing", nil, "unknown"},
		{"match", []clauderuntime.Skill{{Name: "demo", Source: "/project", State: clauderuntime.SkillInstalled}}, "installed"},
		{"other source", []clauderuntime.Skill{{Name: "demo", Source: "/other", State: clauderuntime.SkillEnabled}}, "unknown"},
		{"duplicate", []clauderuntime.Skill{{Name: "demo", Source: "/project", State: clauderuntime.SkillInstalled}, {Name: "demo", Source: "/project", State: clauderuntime.SkillInstalled}}, "unknown"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := skillState("demo", []string{"/project"}, tt.runtime); got != tt.want {
				t.Fatalf("%q want %q", got, tt.want)
			}
		})
	}
}

func TestSkillsPaneProfile(t *testing.T) {
	_, c, source, _ := sidePaneFromNativeAgent(t)
	c.Send(&api.Command{Op: api.OpOpen, Target: source.ID, Args: map[string]string{api.ArgKind: api.PaneSkills}})
	l := nextLayout(t, c, func(l *api.Layout) bool {
		for _, p := range shownPanes(l) {
			if p.Kind == api.PaneSkills {
				return true
			}
		}
		return false
	})
	var pane api.PaneInfo
	for _, p := range shownPanes(l) {
		if p.Kind == api.PaneSkills {
			pane = p
		}
	}
	if pane.Profile != source.Profile {
		t.Fatalf("source profile lost: %+v", pane)
	}
	c.Send(&api.Command{Op: api.OpNewWindow, Args: map[string]string{api.ArgKind: api.PaneTerminal}})
	l = nextLayout(t, c, func(l *api.Layout) bool { return len(l.Windows) == 2 })
	if p := shownPanes(l)[0]; p.Profile == source.Profile {
		t.Fatalf("new window inherited agent: %+v", p)
	}
}
