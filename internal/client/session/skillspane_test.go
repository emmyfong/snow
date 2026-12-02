package session

import (
	"github.com/emmyfong/snow/pkg/api"
	"testing"
)

func TestSkillsPaneOpens(t *testing.T) {
	for _, picker := range []bool{false, true} {
		m, r := chatScreen(t, 100, 30)
		m.Update(&api.PaneKinds{Kinds: []api.PaneKindInfo{{Name: api.PaneSkills, Title: "Skills"}}})
		if picker {
			m.openKindPicker(2)
		} else {
			typeIn(m, "/open skills")
		}
		m.Update(enter)
		wantOpen(t, r, 2, api.PaneSkills)
		if _, ok := m.newOwnPane(api.PaneSkills, 3).(skillsPane); !ok {
			t.Fatal("no skills adapter")
		}
	}
}
