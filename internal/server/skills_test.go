package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/emmyfong/snow/internal/skills"
	"github.com/emmyfong/snow/pkg/api"
)

func skillWorkerFixture(t *testing.T) (*skillsWorker, string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	global, err := skills.GlobalDir()
	if err != nil {
		t.Fatal(err)
	}
	ctx := sideContext{Folder: t.TempDir()}
	project := skills.ProjectDir(ctx.Folder)
	for dir, text := range map[string]string{global: "global", project: "mine"} {
		if err := os.MkdirAll(filepath.Join(dir, "demo"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "demo", "SKILL.md"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return &skillsWorker{ctx: ctx}, filepath.Join(project, "demo", "SKILL.md")
}
func TestUpdateActions(t *testing.T) {
	w, file := skillWorkerFixture(t)
	st := w.run(skillJob{action: "replace", name: "demo"})
	if st.NoticeTitle != "Skill update failed" || !strings.Contains(st.Notice, "review") {
		t.Fatal("replace without review accepted")
	}
	st = w.run(skillJob{action: "review", name: "demo"})
	if st.Notice != "" || len(st.Review) != 1 || st.Review[0].Before != "mine" || st.Review[0].After != "global" {
		t.Fatalf("review %+v", st)
	}
	st = w.run(skillJob{action: "replace", name: "demo"})
	if st.NoticeTitle != "Skill replaced" || !strings.Contains(st.Notice, "Backup:") {
		t.Fatalf("replace %+v", st)
	}
	data, err := os.ReadFile(file)
	if err != nil || string(data) != "global" {
		t.Fatalf("replace %q %v", data, err)
	}
	// The real pane returns worker results only through Apply.
	w, _ = skillWorkerFixture(t)
	apply := make(chan func(), 4)
	ctx := w.ctx
	ctx.Apply = func(f func()) { apply <- f }
	pane, err := openSkills(ctx)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case f := <-apply:
		f()
	case <-time.After(5 * time.Second):
		t.Fatal("initial Apply missing")
	}
	if err := pane.Act("review", map[string]string{"name": "demo"}); err != nil {
		t.Fatal(err)
	}
	select {
	case f := <-apply:
		if !pane.State().(*api.SkillsState).Loading {
			t.Fatal("action finished before Apply")
		}
		f()
	case <-time.After(5 * time.Second):
		t.Fatal("worker Apply missing")
	}
	if err := pane.Act("replace", map[string]string{"name": "demo"}); err != nil {
		t.Fatal(err)
	}
	select {
	case f := <-apply:
		if !pane.State().(*api.SkillsState).Loading {
			t.Fatal("replace finished before Apply")
		}
		f()
		if !strings.Contains(pane.State().(*api.SkillsState).Notice, "Backup:") {
			t.Fatal("worker did not replace")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("replace Apply missing")
	}
	if err := pane.Close(); err != nil {
		t.Fatal(err)
	}
}
func TestUpdateRefusesChangedReview(t *testing.T) {
	w, file := skillWorkerFixture(t)
	w.run(skillJob{action: "review", name: "demo"})
	if err := os.WriteFile(file, []byte("latest"), 0o600); err != nil {
		t.Fatal(err)
	}
	st := w.run(skillJob{action: "replace", name: "demo"})
	if !strings.Contains(st.Notice, "changed since review") {
		t.Fatalf("stale review %+v", st)
	}
	data, err := os.ReadFile(file)
	if err != nil || string(data) != "latest" {
		t.Fatalf("lost latest: %q %v", data, err)
	}
}
func TestNoAutoUpdate(t *testing.T) {
	w, file := skillWorkerFixture(t)
	s := newTestServer(t)
	c := connect(t, s, 80, 24)
	attachIn(t, c, w.ctx.Folder)
	st := readSkills(w.ctx)
	if len(st.Review) != 0 || st.ReviewName != "" {
		t.Fatal("automatic update review")
	}
	data, err := os.ReadFile(file)
	if err != nil || string(data) != "mine" {
		t.Fatalf("automatic update: %q %v", data, err)
	}
}
