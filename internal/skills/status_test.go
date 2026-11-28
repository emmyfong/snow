package skills

import (
	"os"
	"path/filepath"
	"testing"
)

// TestSkillCopyStatus: the four statuses come from the name and the bytes. A
// name in both folders with different content is "differs from global", not an
// error.
func TestSkillCopyStatus(t *testing.T) {
	files := map[string]string{"SKILL.md": "same", "notes.txt": "keep"}
	cases := []struct {
		name    string
		global  map[string]string
		project map[string]string
		want    Status
	}{
		{"same", files, files, SameAsGlobal},
		{"changed", map[string]string{"SKILL.md": "one"}, map[string]string{"SKILL.md": "two"}, DiffersFromGlobal},
		{"extra file", map[string]string{"SKILL.md": "one"}, map[string]string{"SKILL.md": "one", "extra.txt": "x"}, DiffersFromGlobal},
		{"missing file", map[string]string{"SKILL.md": "one", "notes.txt": "x"}, map[string]string{"SKILL.md": "one"}, DiffersFromGlobal},
		{"project only", nil, map[string]string{"SKILL.md": "one"}, ProjectOnly},
		{"not copied", map[string]string{"SKILL.md": "one"}, nil, NotCopied},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			global, project := t.TempDir(), t.TempDir()
			if c.global != nil {
				writeSkill(t, global, "demo", c.global)
			}
			if c.project != nil {
				writeSkill(t, project, "demo", c.project)
			}
			rows, err := Rows(global, project)
			if err != nil {
				t.Fatal(err)
			}
			if len(rows) != 1 {
				t.Fatalf("%d rows, want 1: %+v", len(rows), rows)
			}
			if rows[0].Status != c.want {
				t.Fatalf("status %q, want %q", rows[0].Status, c.want)
			}
			if rows[0].Reason != "" {
				t.Fatalf("reason %q, want none", rows[0].Reason)
			}
		})
	}
}

// TestSkillCopyStatusLineEndings: a line ending change is a difference. The
// list compares bytes and does not normalize them.
func TestSkillCopyStatusLineEndings(t *testing.T) {
	global, project := t.TempDir(), t.TempDir()
	writeSkill(t, global, "demo", map[string]string{"SKILL.md": "one\ntwo\n"})
	writeSkill(t, project, "demo", map[string]string{"SKILL.md": "one\r\ntwo\r\n"})
	rows, err := Rows(global, project)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Status != DiffersFromGlobal {
		t.Fatalf("rows = %+v, want one row that differs", rows)
	}
}

// TestSkillListMissingFolders: a missing global or project folder is an empty
// list, not an error.
func TestSkillListMissingFolders(t *testing.T) {
	rows, err := Rows(filepath.Join(t.TempDir(), "missing"), filepath.Join(t.TempDir(), "missing"))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 0 {
		t.Fatalf("%d rows, want none: %+v", len(rows), rows)
	}
}

// TestSkillListNoCreate: listing does not create the global folder.
func TestSkillListNoCreate(t *testing.T) {
	global := filepath.Join(t.TempDir(), "skills")
	if _, err := Rows(global, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(global); !os.IsNotExist(err) {
		t.Fatalf("listing created %s: %v", global, err)
	}
}
