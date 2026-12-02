package clauderuntime

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// writeSkill creates a skill folder with a SKILL.md front matter.
func writeSkill(t *testing.T, dir, name, description string) {
	t.Helper()
	p := filepath.Join(dir, name, "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	text := "---\nname: " + name + "\ndescription: " + description + "\n---\n\n# " + name + "\n"
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestRuntimeSkillList: two skills of the same name stay two rows, told apart
// by the folder that holds them. A folder with no SKILL.md is not a skill.
func TestRuntimeSkillList(t *testing.T) {
	connection := t.TempDir()
	project := t.TempDir()
	writeSkill(t, connection, "demo", "connection demo")
	writeSkill(t, project, "demo", "project demo")
	writeSkill(t, project, "other", "other")
	if err := os.MkdirAll(filepath.Join(project, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(project, ".tmp"), 0o755); err != nil {
		t.Fatal(err)
	}

	got, err := Skills(connection, project)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("%d skills, want 3: %+v", len(got), got)
	}
	var demos []Skill
	for _, s := range got {
		if s.Name == "demo" {
			demos = append(demos, s)
		}
	}
	if len(demos) != 2 {
		t.Fatalf("%d demo skills, want 2: %+v", len(demos), got)
	}
	if demos[0].Source == demos[1].Source {
		t.Fatalf("both demo skills name source %q", demos[0].Source)
	}
	if demos[0].Description == "" || demos[1].Description == "" {
		t.Fatalf("a demo skill has no description: %+v", demos)
	}
	for _, s := range got {
		if s.State != SkillInstalled {
			t.Fatalf("%s state %q, want %q", s.Name, s.State, SkillInstalled)
		}
	}
}

// TestRuntimeSkillInvoke: /skill:name becomes the runtime's command for the
// one skill of that name.
func TestRuntimeSkillInvoke(t *testing.T) {
	project := t.TempDir()
	writeSkill(t, project, "demo", "demo")
	skills, err := Skills("", project)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Invoke(Supported(), skills, "/skill:demo")
	if err != nil {
		t.Fatal(err)
	}
	if got != "/demo" {
		t.Fatalf("Invoke = %q, want %q", got, "/demo")
	}
}

// TestRuntimeSkillUnavailable: a missing capability, a missing skill, an
// ambiguous name, and a bad name each return a clear error, and no command.
func TestRuntimeSkillUnavailable(t *testing.T) {
	one := []Skill{{Name: "demo", Source: "a"}}
	two := []Skill{{Name: "demo", Source: "a"}, {Name: "demo", Source: "b"}}
	cases := []struct {
		name   string
		caps   Capabilities
		skills []Skill
		want   error
	}{
		{"unsupported runtime", Capabilities{}, one, ErrSkillUnavailable},
		{"missing skill", Supported(), nil, ErrSkillUnavailable},
		{"ambiguous name", Supported(), two, ErrSkillAmbiguous},
		{"bad name", Supported(), one, ErrSkillName},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			name := "demo"
			if c.name == "bad name" {
				name = "../demo"
			}
			cmd, err := Invoke(c.caps, c.skills, name)
			if !errors.Is(err, c.want) {
				t.Fatalf("Invoke: %v, want %v", err, c.want)
			}
			if cmd != "" {
				t.Fatalf("Invoke = %q, want no command", cmd)
			}
		})
	}
}

// TestRuntimeSkillState: the five state words are the whole set, and a word
// the runtime does not report reads as unknown.
func TestRuntimeSkillState(t *testing.T) {
	all := []SkillState{SkillInstalled, SkillEnabled, SkillObservedUse, SkillUnsupported, SkillUnknown}
	for _, s := range all {
		if got := s.StateOrUnknown(); got != s {
			t.Fatalf("%q reads as %q", s, got)
		}
	}
	for _, raw := range []SkillState{"", "bogus"} {
		if got := raw.StateOrUnknown(); got != SkillUnknown {
			t.Fatalf("%q reads as %q, want %q", raw, got, SkillUnknown)
		}
	}
}

func TestRuntimeSkillNoFollowHeader(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "demo")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(target, []byte("---\ndescription: outside\n---\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, "SKILL.md")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	got, err := Skills(root, "")
	if err == nil || len(got) > 0 {
		t.Fatalf("read linked header: %+v %v", got, err)
	}
}
func TestRuntimeSkillWSLDir(t *testing.T) {
	p := Profile{ConfigDir: "~/.local/state/snow/runtimes/c1/claude", Distro: "Ubuntu"}
	if got := SkillDir(p); got != "~/.local/state/snow/runtimes/c1/claude/skills" {
		t.Fatalf("WSL skill path %q", got)
	}
}
