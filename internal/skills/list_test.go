package skills

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

// writeSkill creates a skill folder with the given files.
func writeSkill(t *testing.T, root, name string, files map[string]string) {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for rel, text := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// rowOf returns the row named name, or fails.
func rowOf(t *testing.T, rows []Row, name string) Row {
	t.Helper()
	for _, r := range rows {
		if r.Name == name {
			return r
		}
	}
	t.Fatalf("no row %q in %+v", name, rows)
	return Row{}
}

// TestSkillListGlobalAndProject: the list joins the two folders by name. A
// folder with no SKILL.md and a folder whose name starts with a dot are not
// skills.
func TestSkillListGlobalAndProject(t *testing.T) {
	global, project := t.TempDir(), t.TempDir()
	writeSkill(t, global, "alpha", map[string]string{"SKILL.md": "alpha"})
	writeSkill(t, project, "alpha", map[string]string{"SKILL.md": "alpha"})
	writeSkill(t, global, "beta", map[string]string{"SKILL.md": "beta global"})
	writeSkill(t, project, "beta", map[string]string{"SKILL.md": "beta project"})
	writeSkill(t, global, "gamma", map[string]string{"SKILL.md": "gamma"})
	writeSkill(t, project, "delta", map[string]string{"SKILL.md": "delta"})
	for _, dir := range []string{global, project} {
		if err := os.MkdirAll(filepath.Join(dir, "noskill"), 0o755); err != nil {
			t.Fatal(err)
		}
		writeSkill(t, dir, ".hidden", map[string]string{"SKILL.md": "hidden"})
	}

	rows, err := Rows(global, project)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, r := range rows {
		names = append(names, r.Name)
	}
	if want := []string{"alpha", "beta", "delta", "gamma"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("rows %q, want %q", names, want)
	}

	cases := []struct {
		name                string
		inGlobal, inProject bool
		status              Status
	}{
		{"alpha", true, true, SameAsGlobal},
		{"beta", true, true, DiffersFromGlobal},
		{"delta", false, true, ProjectOnly},
		{"gamma", true, false, NotCopied},
	}
	for _, c := range cases {
		r := rowOf(t, rows, c.name)
		if r.InGlobal != c.inGlobal || r.InProject != c.inProject || r.Status != c.status {
			t.Fatalf("%s = %+v, want global %v, project %v, status %q", c.name, r, c.inGlobal, c.inProject, c.status)
		}
		if r.Reason != "" {
			t.Fatalf("%s reason %q, want none", c.name, r.Reason)
		}
	}
}

// TestSkillListNoFollow: a symbolic link inside a skill folder is reported
// with its name and a reason. The list does not follow it or read through it.
func TestSkillListNoFollow(t *testing.T) {
	global, project := t.TempDir(), t.TempDir()
	writeSkill(t, global, "demo", map[string]string{"SKILL.md": "demo"})
	writeSkill(t, project, "demo", map[string]string{"SKILL.md": "demo"})
	outside := filepath.Join(t.TempDir(), "outside.txt")
	if err := os.WriteFile(outside, []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(global, "demo", "link")
	if err := os.Symlink(outside, link); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("cannot create a symbolic link: %v", err)
		}
		t.Fatal(err)
	}

	rows, err := Rows(global, project)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("%d rows, want 1: %+v", len(rows), rows)
	}
	if rows[0].Name != "demo" || rows[0].Status != "" {
		t.Fatalf("row = %+v, want demo with no status", rows[0])
	}
	if !strings.Contains(rows[0].Reason, "link") || !strings.Contains(rows[0].Reason, "symbolic link") {
		t.Fatalf("reason %q, want it to name the symbolic link", rows[0].Reason)
	}
}

func TestSkillListNoFollowHeader(t *testing.T) {
	global := t.TempDir()
	writeSkill(t, global, "demo", map[string]string{})
	target := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(target, []byte("outside"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(global, "demo", "SKILL.md")); err != nil {
		if runtime.GOOS == "windows" {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	rows, err := Rows(global, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Status != "" || !strings.Contains(rows[0].Reason, "symbolic link") {
		t.Fatalf("rows=%+v", rows)
	}
}

func TestSkillListUnreadableRow(t *testing.T) {
	for _, side := range []string{"global", "project", "both"} {
		for _, locked := range []string{".", "private", "SKILL.md"} {
			t.Run(side+"/"+locked, func(t *testing.T) {
				global, project := t.TempDir(), t.TempDir()
				writeSkill(t, global, "good", map[string]string{"SKILL.md": "good"})
				root := global
				if side == "project" {
					root = project
				}
				writeSkill(t, root, "bad", map[string]string{"SKILL.md": "bad", "private/data": "locked"})
				if side == "both" {
					writeSkill(t, project, "bad", map[string]string{"SKILL.md": "bad"})
				}
				path := filepath.Join(root, "bad", locked)
				info, err := os.Stat(path)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.Chmod(path, 0); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					if err := os.Chmod(path, info.Mode().Perm()); err != nil {
						t.Error(err)
					}
				})
				probe := filepath.Join(root, "bad", "SKILL.md")
				if locked == "private" {
					probe = filepath.Join(path, "data")
				}
				if _, err := os.ReadFile(probe); !errors.Is(err, os.ErrPermission) {
					t.Skipf("cannot establish unreadable path: %v", err)
				}
				rows, err := Rows(global, project)
				if err != nil {
					t.Fatal(err)
				}
				bad := rowOf(t, rows, "bad")
				problem := "SKILL.md"
				if locked == "private" {
					problem = "private"
				}
				wantGlobal, wantProject := side != "project", side != "global"
				if !strings.Contains(bad.Reason, problem) || bad.Status != "" || bad.InGlobal != wantGlobal || bad.InProject != wantProject {
					t.Fatalf("unreadable row=%+v", bad)
				}
				good := rowOf(t, rows, "good")
				if good.Status != NotCopied || good.Reason != "" {
					t.Fatalf("healthy row=%+v", good)
				}
			})
		}
	}
}

func TestSkillListUnreadableRoot(t *testing.T) {
	global := t.TempDir()
	if err := os.Chmod(global, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(global, 0o700); err != nil {
			t.Error(err)
		}
	})
	if _, err := os.ReadDir(global); !errors.Is(err, os.ErrPermission) {
		t.Skipf("cannot establish unreadable root: %v", err)
	}
	if _, err := Rows(global, t.TempDir()); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("folder-list error=%v", err)
	}
}
