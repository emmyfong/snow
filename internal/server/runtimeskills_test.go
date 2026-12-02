package server

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/emmyfong/snow/internal/clauderuntime"
	"github.com/emmyfong/snow/internal/shell"
	"github.com/emmyfong/snow/internal/skills"
)

func TestRuntimeSkillCatalogOwnRoots(t *testing.T) {
	root := t.TempDir()
	connection, err := clauderuntime.CreateConnection(root, "", clauderuntime.Subscription)
	if err != nil {
		t.Fatal(err)
	}
	profile, err := clauderuntime.ProfileFor(root, connection)
	if err != nil {
		t.Fatal(err)
	}
	facts := runtimeFacts{folder: t.TempDir()}
	project := skills.ProjectDir(facts.folder)
	conn := clauderuntime.SkillDir(profile)
	for _, dir := range []string{project, conn} {
		if err := os.MkdirAll(filepath.Join(dir, "demo"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "demo", "SKILL.md"), []byte("---\ndescription: demo\n---\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s := &Server{opts: Options{Chat: &ChatOptions{Runtime: &RuntimeOptions{Root: root}}}}
	catalog, err := s.runtimeSkills(facts, connection.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(catalog) != 2 || catalog[0].Source == catalog[1].Source {
		t.Fatalf("sources merged: %+v", catalog)
	}
	if _, err := clauderuntime.Invoke(clauderuntime.Supported(), catalog, "/skill:demo"); !errors.Is(err, clauderuntime.ErrSkillAmbiguous) {
		t.Fatalf("ambiguous invocation %v", err)
	}
	wsl, err := clauderuntime.CreateConnection(root, "Ubuntu", clauderuntime.Subscription)
	if err != nil {
		t.Fatal(err)
	}
	facts.host = shell.Profile{Kind: shell.KindWSL, Distro: "Ubuntu"}
	if _, err := s.runtimeSkills(facts, wsl.ID); !errors.Is(err, clauderuntime.ErrSkillUnavailable) {
		t.Fatalf("unverified WSL root: %v", err)
	}
}
func TestRuntimeSkillCatalogRefusesLinkedScope(t *testing.T) {
	root := t.TempDir()
	connection, err := clauderuntime.CreateConnection(root, "", clauderuntime.Subscription)
	if err != nil {
		t.Fatal(err)
	}
	facts := runtimeFacts{folder: t.TempDir()}
	if err := os.Symlink(t.TempDir(), filepath.Join(facts.folder, ".claude")); err != nil {
		t.Skip(err)
	}
	s := &Server{opts: Options{Chat: &ChatOptions{Runtime: &RuntimeOptions{Root: root}}}}
	if _, err := s.runtimeSkills(facts, connection.ID); err == nil {
		t.Fatal("followed linked project scope")
	}
}
