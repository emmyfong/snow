package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/emmyfong/snow/internal/skills"
	"github.com/emmyfong/snow/pkg/api"
)

func TestSkillControlScope(t *testing.T) {
	p := &skillsPane{state: api.SkillsState{Scope: "project", Applies: skillsApplies}}
	st := p.State().(*api.SkillsState)
	if st.Scope != "project" || !strings.Contains(st.Applies, "next Claude process") || !strings.Contains(st.Applies, "Existing conversation instructions remain") {
		t.Fatalf("scope: %+v", st)
	}
}
func TestUnsupportedSkillToggle(t *testing.T) {
	p := &skillsPane{}
	if err := p.Act("toggle", map[string]string{"name": "demo", "on": "true"}); err != nil {
		t.Fatal(err)
	}
	if p.state.NoticeTitle != "Skill control unavailable" || !strings.Contains(p.state.Notice, "no verified") {
		t.Fatalf("state %+v", p.state)
	}
}
func TestSkillDiskCopyDoesNotImplyRuntimeState(t *testing.T) {
	ctx := sideContext{Folder: t.TempDir()}
	dir := filepath.Join(skills.ProjectDir(ctx.Folder), "only-in-this-test")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("on disk"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := readSkills(ctx)
	for _, row := range state.Rows {
		if row.Name == "only-in-this-test" {
			if row.State != "unknown" || row.Copy != "project only" {
				t.Fatalf("disk state: %+v", row)
			}
			return
		}
	}
	t.Fatalf("missing disk skill: %+v", state)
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

func TestCopyActionRefusesExisting(t *testing.T) {
	ctx := sideContext{Folder: t.TempDir()}
	project := skills.ProjectDir(ctx.Folder)
	if err := os.MkdirAll(filepath.Join(project, "demo"), 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(project, "demo", "SKILL.md")
	if err := os.WriteFile(target, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	st := runSkillJob(ctx, skillJob{action: "copy", name: "demo"})
	if st.NoticeTitle != "Skill update failed" || st.Notice == "" {
		t.Fatal("missing existing-skill notice")
	}
	data, err := os.ReadFile(target)
	if err != nil || string(data) != "mine" {
		t.Fatalf("modified project: %q %v", data, err)
	}
}
