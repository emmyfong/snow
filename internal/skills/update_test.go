package skills

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestSkillDiffFiles(t *testing.T) {
	global, project := t.TempDir(), t.TempDir()
	writeSkill(t, global, "demo", map[string]string{"SKILL.md": "global\n", "added": "add\n", "same": "same", "binary": "\x00global"})
	writeSkill(t, project, "demo", map[string]string{"SKILL.md": "mine\n", "removed": "old\n", "same": "same", "binary": "\x00mine"})
	got, err := Diff(filepath.Join(project, "demo"), filepath.Join(global, "demo"))
	if err != nil {
		t.Fatal(err)
	}
	want := []FileDiff{{Path: "SKILL.md", Kind: "changed", Before: "mine\n", After: "global\n"}, {Path: "added", Kind: "added", After: "add\n"}, {Path: "binary", Kind: "binary"}, {Path: "removed", Kind: "removed", Before: "old\n"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("diff=%+v", got)
	}
}
func TestReplaceKeepsBackup(t *testing.T) {
	global, project, backups := t.TempDir(), t.TempDir(), t.TempDir()
	writeSkill(t, global, "demo", map[string]string{"SKILL.md": "global", "new": "new"})
	writeSkill(t, project, "demo", map[string]string{"SKILL.md": "mine", "old": "old"})
	copyDir := filepath.Join(project, "demo")
	before, _, _ := tree(copyDir)
	backup, err := Replace(copyDir, filepath.Join(global, "demo"), backups, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	saved, _, err := tree(backup.Backup)
	if err != nil || !reflect.DeepEqual(saved, before) {
		t.Fatalf("backup=%+v %v", saved, err)
	}
	got, _, _ := tree(copyDir)
	want, _, _ := tree(filepath.Join(global, "demo"))
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("replacement differs: %+v", got)
	}
}
func TestReplaceRestoresOnFailure(t *testing.T) {
	for _, mode := range []string{"copy failure", "cross volume", "backup copy failure", "retire failure", "install failure"} {
		t.Run(mode, func(t *testing.T) {
			global, project, backups := t.TempDir(), t.TempDir(), t.TempDir()
			writeSkill(t, global, "demo", map[string]string{"SKILL.md": "global"})
			writeSkill(t, project, "demo", map[string]string{"SKILL.md": "mine"})
			copyDir := filepath.Join(project, "demo")
			globalDir := filepath.Join(global, "demo")
			oldRename := rename
			defer func() { rename = oldRename }()
			rename = func(src, dst string) error {
				if src == copyDir && filepath.Dir(dst) == backups {
					return crossVolumeError()
				}
				if mode == "retire failure" && src == copyDir {
					return os.ErrPermission
				}
				if mode == "install failure" && dst == copyDir && strings.Contains(src, ".replace-") {
					return os.ErrPermission
				}
				return oldRename(src, dst)
			}
			if mode == "copy failure" {
				globalDir = filepath.Join(global, "missing")
			}
			if mode == "backup copy failure" {
				backups = filepath.Join(backups, "file")
				if err := os.WriteFile(backups, []byte("blocked"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			_, err := Replace(copyDir, globalDir, backups, time.Now())
			if mode == "cross volume" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil {
				t.Fatal("wanted failure")
			}
			data, readErr := os.ReadFile(filepath.Join(copyDir, "SKILL.md"))
			if readErr != nil || string(data) != "mine" {
				t.Fatalf("lost original: %q %v; replace=%v", data, readErr, err)
			}
			if mode == "retire failure" {
				entries, e := os.ReadDir(backups)
				if e != nil || len(entries) > 0 {
					t.Fatalf("backup left after no change: %v %v", entries, e)
				}
			}
		})
	}
}
func TestReplaceRejectsLinkedCopy(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "demo")); err != nil {
		t.Skip(err)
	}
	_, err := Replace(filepath.Join(root, "demo"), t.TempDir(), t.TempDir(), time.Now())
	if err == nil {
		t.Fatal("accepted link")
	}
	if !errors.Is(err, os.ErrNotExist) {
		if _, e := os.Stat(outside); e != nil {
			t.Fatal("outside removed")
		}
	}
}

func TestReplaceReviewedRefusesNewCopy(t *testing.T) {
	global, project := t.TempDir(), t.TempDir()
	writeSkill(t, global, "demo", map[string]string{"SKILL.md": "global"})
	writeSkill(t, project, "demo", map[string]string{"SKILL.md": "mine"})
	copyDir, globalDir := filepath.Join(project, "demo"), filepath.Join(global, "demo")
	expected, err := Fingerprint(copyDir, globalDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(copyDir, "SKILL.md"), []byte("latest"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReplaceReviewed(copyDir, globalDir, t.TempDir(), time.Now(), expected); err == nil {
		t.Fatal("accepted changed copy")
	}
	data, err := os.ReadFile(filepath.Join(copyDir, "SKILL.md"))
	if err != nil || string(data) != "latest" {
		t.Fatalf("latest lost: %q %v", data, err)
	}
}
func TestReplaceRestoresEditDuringMove(t *testing.T) {
	global, project, backups := t.TempDir(), t.TempDir(), t.TempDir()
	writeSkill(t, global, "demo", map[string]string{"SKILL.md": "global"})
	writeSkill(t, project, "demo", map[string]string{"SKILL.md": "mine"})
	copyDir, globalDir := filepath.Join(project, "demo"), filepath.Join(global, "demo")
	old := rename
	defer func() { rename = old }()
	rename = func(src, dst string) error {
		if err := old(src, dst); err != nil {
			return err
		}
		if src == copyDir {
			return os.WriteFile(filepath.Join(dst, "SKILL.md"), []byte("latest"), 0o600)
		}
		return nil
	}
	if _, err := Replace(copyDir, globalDir, backups, time.Now()); err == nil {
		t.Fatal("accepted edit during move")
	}
	data, err := os.ReadFile(filepath.Join(copyDir, "SKILL.md"))
	if err != nil || string(data) != "latest" {
		t.Fatalf("latest lost: %q %v", data, err)
	}
}

func TestReplaceBackupCopyFailureKeepsOriginal(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix permissions")
	}
	global, project, backups := t.TempDir(), t.TempDir(), t.TempDir()
	writeSkill(t, global, "demo", map[string]string{"SKILL.md": "global"})
	writeSkill(t, project, "demo", map[string]string{"SKILL.md": "mine"})
	copyDir, globalDir := filepath.Join(project, "demo"), filepath.Join(global, "demo")
	file := filepath.Join(copyDir, "SKILL.md")
	old := rename
	defer func() { rename = old }()
	rename = func(src, dst string) error {
		if src == copyDir && filepath.Dir(dst) == backups {
			if err := os.Chmod(file, 0); err != nil {
				return err
			}
			return crossVolumeError()
		}
		return old(src, dst)
	}
	_, replaceErr := Replace(copyDir, globalDir, backups, time.Now())
	if err := os.Chmod(file, 0o600); err != nil {
		t.Fatal(err)
	}
	if replaceErr == nil {
		t.Fatal("backup copy unexpectedly succeeded")
	}
	data, err := os.ReadFile(file)
	if err != nil || string(data) != "mine" {
		t.Fatalf("original lost %q %v", data, err)
	}
	assertEmpty(t, backups)
}
