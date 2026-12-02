package server

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"

	"github.com/emmyfong/snow/internal/skills"
)

func TestSkillsReplaceReportsRecovery(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("real cross-volume fixture uses Linux /dev/shm")
	}
	w, _ := skillWorkerFixture(t)
	project, err := os.MkdirTemp("/dev/shm", "snow-skill-recovery-")
	if err != nil {
		t.Skipf("cross-volume fixture unavailable: %v", err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(project); err != nil {
			t.Error(err)
		}
	})
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	probe := filepath.Join(project, "probe")
	if err := os.Mkdir(probe, 0o700); err != nil {
		t.Fatal(err)
	}
	probeTarget := filepath.Join(home, "volume-probe")
	if err := os.Rename(probe, probeTarget); !errors.Is(err, syscall.EXDEV) {
		t.Skipf("cannot establish cross-volume rename: %v", err)
	}
	w.ctx.Folder = project
	copyDir := filepath.Join(skills.ProjectDir(project), "demo")
	if err := os.MkdirAll(copyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	originalPath := filepath.Join(copyDir, "SKILL.md")
	if err := os.WriteFile(originalPath, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	original, err := os.OpenFile(originalPath, os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := original.Close(); err != nil {
			t.Error(err)
		}
	}()
	reviewed := w.run(skillJob{action: "review", name: "demo"})
	if reviewed.Notice != "" {
		t.Fatal(reviewed.Notice)
	}
	replaced := w.run(skillJob{action: "replace", name: "demo"})
	backup, recovery, ok := strings.Cut(replaced.Notice, "; Recovery original: ")
	if !ok || !strings.HasPrefix(backup, "Backup: ") {
		t.Fatalf("notice=%q", replaced.Notice)
	}
	backup = strings.TrimPrefix(backup, "Backup: ")
	if filepath.Dir(recovery) != filepath.Dir(copyDir) {
		t.Fatalf("recovery=%q", recovery)
	}
	if _, err := original.WriteAt([]byte("late"), 0); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		filepath.Join(backup, "SKILL.md"):   "mine",
		filepath.Join(recovery, "SKILL.md"): "late",
		originalPath:                        "global",
	} {
		data, err := os.ReadFile(path)
		if err != nil || string(data) != want {
			t.Fatalf("%s=%q, want %q: %v", path, data, want, err)
		}
	}
}
