package skills

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestReplaceRetainsCrossVolumeOriginal(t *testing.T) {
	for _, openHandle := range []bool{false, true} {
		name := "archive and recovery"
		if openHandle {
			name = "late open handle write"
		}
		t.Run(name, func(t *testing.T) {
			if openHandle && runtime.GOOS == "windows" {
				t.Skip("Windows may refuse retirement of a file with an open handle")
			}

			global, project, backups := t.TempDir(), t.TempDir(), t.TempDir()
			writeSkill(t, global, "demo", map[string]string{"SKILL.md": "global"})
			writeSkill(t, project, "demo", map[string]string{"SKILL.md": "mine"})
			copyDir, globalDir := filepath.Join(project, "demo"), filepath.Join(global, "demo")
			var original *os.File
			if openHandle {
				var err error
				original, err = os.OpenFile(filepath.Join(copyDir, "SKILL.md"), os.O_WRONLY, 0o600)
				if err != nil {
					t.Fatal(err)
				}
				defer func() {
					if err := original.Close(); err != nil {
						t.Error(err)
					}
				}()
			}
			old := rename
			defer func() { rename = old }()
			rename = func(src, dst string) error {
				if src == copyDir && filepath.Dir(dst) == backups {
					return crossVolumeError()
				}
				if openHandle && dst == copyDir && strings.Contains(src, ".replace-") {
					if _, err := original.WriteAt([]byte("late"), 0); err != nil {
						return err
					}
				}
				return old(src, dst)
			}
			backup, err := Replace(copyDir, globalDir, backups, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			archived, err := os.ReadFile(filepath.Join(backup.Backup, "SKILL.md"))
			if err != nil || string(archived) != "mine" {
				t.Fatalf("archive=%q %v", archived, err)
			}

			if backup.Recovery == "" || filepath.Dir(backup.Recovery) != project {
				t.Fatalf("recovery path=%q", backup.Recovery)
			}
			want := "mine"
			if openHandle {
				if _, err := original.WriteAt([]byte("post"), 0); err != nil {
					t.Fatal(err)
				}
				want = "post"
			}
			data, err := os.ReadFile(filepath.Join(backup.Recovery, "SKILL.md"))
			if err != nil || string(data) != want {
				t.Fatalf("recovery=%q %v", data, err)
			}
			installed, err := os.ReadFile(filepath.Join(copyDir, "SKILL.md"))
			if err != nil || string(installed) != "global" {
				t.Fatalf("installed=%q %v", installed, err)
			}
			rows, err := Rows(global, project)
			if err != nil || len(rows) != 1 || rows[0].Status != SameAsGlobal {
				t.Fatalf("rows=%+v %v", rows, err)
			}
		})
	}
}
