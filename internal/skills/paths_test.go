package skills

import (
	"os"
	"path/filepath"
	"testing"
)

// TestGlobalSkillDir: the global folder is ~/.snow/skills for the current
// user.
func TestGlobalSkillDir(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	got, err := GlobalDir()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(home, ".snow", "skills")
	if got != want {
		t.Fatalf("GlobalDir = %q, want %q", got, want)
	}
}

// TestProjectSkillDir: a project's skills folder is .claude/skills under the
// project folder.
func TestProjectSkillDir(t *testing.T) {
	got := ProjectDir(filepath.Join("work", "project"))
	want := filepath.Join("work", "project", ".claude", "skills")
	if got != want {
		t.Fatalf("ProjectDir = %q, want %q", got, want)
	}
}
