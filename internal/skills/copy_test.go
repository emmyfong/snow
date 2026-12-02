package skills

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

func TestCopySkill(t *testing.T) {
	for _, files := range []map[string]string{{"SKILL.md": "one"}, {"SKILL.md": "one\r\n", "sub/file": "bytes\x00", ".hidden": "keep"}} {
		t.Run("tree", func(t *testing.T) {
			src, dst := t.TempDir(), t.TempDir()
			writeSkill(t, src, "demo", files)
			if err := Copy(filepath.Join(src, "demo"), dst, "demo"); err != nil {
				t.Fatal(err)
			}
			got, reason, err := tree(filepath.Join(dst, "demo"))
			if err != nil || reason != "" {
				t.Fatalf("%s %v", reason, err)
			}
			want, _, _ := tree(filepath.Join(src, "demo"))
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("copy differs: %+v", got)
			}
		})
	}
}
func TestCopyRefusesExisting(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	writeSkill(t, src, "demo", map[string]string{"SKILL.md": "global"})
	writeSkill(t, dst, "demo", map[string]string{"SKILL.md": "mine"})
	if err := Copy(filepath.Join(src, "demo"), dst, "demo"); !errors.Is(err, ErrSkillExists) {
		t.Fatalf("error=%v", err)
	}
	data, err := os.ReadFile(filepath.Join(dst, "demo", "SKILL.md"))
	if err != nil || string(data) != "mine" {
		t.Fatalf("copy changed: %q %v", data, err)
	}
}
func TestCopyLeavesNoPartial(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix permissions")
	}
	src, dst := t.TempDir(), t.TempDir()
	writeSkill(t, src, "demo", map[string]string{"SKILL.md": "global", "locked": "secret"})
	file := filepath.Join(src, "demo", "locked")
	if err := os.Chmod(file, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(file, 0o600); err != nil {
			t.Error(err)
		}
	})
	if _, err := os.ReadFile(file); err == nil {
		t.Skip("user can read mode 000")
	}
	if err := Copy(filepath.Join(src, "demo"), dst, "demo"); err == nil {
		t.Fatal("copy succeeded")
	}
	assertEmpty(t, dst)
}
func TestCopyRejectsBadName(t *testing.T) {
	for _, name := range []string{"", ".", "..", "a/b", `a\b`, ".hidden"} {
		t.Run(name, func(t *testing.T) {
			dst := t.TempDir()
			if err := Copy("missing", dst, name); err == nil {
				t.Fatal("accepted bad name")
			}
			assertEmpty(t, dst)
		})
	}
}
func TestCopyRefusesSymlink(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	writeSkill(t, src, "demo", map[string]string{"SKILL.md": "global"})
	if err := os.Symlink(filepath.Join(src, "demo", "SKILL.md"), filepath.Join(src, "demo", "link")); err != nil {
		t.Skip(err)
	}
	if err := Copy(filepath.Join(src, "demo"), dst, "demo"); err == nil {
		t.Fatal("followed link")
	}
	assertEmpty(t, dst)
}
func TestCopyRefusesAppearingDirectory(t *testing.T) {
	dst := t.TempDir()
	temp := filepath.Join(dst, "temp")
	final := filepath.Join(dst, "demo")
	if err := os.Mkdir(temp, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(final, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := renameNew(temp, final); err == nil {
		t.Fatal("overwrote existing empty directory")
	}
	if _, err := os.Stat(temp); err != nil {
		t.Fatalf("source lost: %v", err)
	}
}
func assertEmpty(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("partial copy: %v %v", entries, err)
	}
}

func TestCopyRefusesLinkedScope(t *testing.T) {
	outside, root, dst := t.TempDir(), t.TempDir(), t.TempDir()
	writeSkill(t, outside, "demo", map[string]string{"SKILL.md": "outside"})
	if err := os.Symlink(outside, filepath.Join(root, "skills")); err != nil {
		t.Skip(err)
	}
	if err := Copy(filepath.Join(root, "skills", "demo"), dst, "demo"); err == nil {
		t.Fatal("followed linked skills root")
	}
	assertEmpty(t, dst)
}
