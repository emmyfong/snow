package clauderuntime

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/emmyfong/snow/pkg/api"
)

func writeSkillIdentity(t *testing.T, root, folder, header string) {
	t.Helper()
	writeSkill(t, root, folder, "demo")
	if err := os.WriteFile(filepath.Join(root, folder, "SKILL.md"), []byte(header), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRuntimeSkillCommandIdentity(t *testing.T) {
	for _, tt := range []struct {
		name, header, command string
	}{
		{"alias", "---\nname: demo\ndescription: demo\n---\n", "/demo"},
		{"quoted alias", "---\nname: 'demo' # command\ndescription: demo\n---\n", "/demo"},
		{"folder fallback", "---\ndescription: demo\n---\n", "/folder"},
		{"no frontmatter", "Skill body\nname: demo\n", "/folder"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			writeSkillIdentity(t, root, "folder", tt.header)
			catalog, err := Skills("", root)
			if err != nil || len(catalog) != 1 {
				t.Fatalf("catalog=%+v error=%v", catalog, err)
			}
			if catalog[0].Name != "folder" || catalog[0].Source != root {
				t.Fatalf("folder identity changed: %+v", catalog[0])
			}
			for _, name := range []string{"/skill:folder", "/skill:" + tt.command[1:]} {
				command, err := Invoke(Supported(), catalog, name)
				if err != nil || command != tt.command {
					t.Fatalf("Invoke(%q)=%q %v, want %q", name, command, err, tt.command)
				}
			}
		})
	}
}

func TestRuntimeSkillCommandIdentityUnavailable(t *testing.T) {
	for _, header := range []string{
		"---\nname: ''\n---\n",
		"---\nname: bad name\n---\n",
		"---\nname: demo\\nother\n---\n",
		"---\nname: [demo]\n---\n",
		"---\nname: demo\nname: other\n---\n",
		"---\nname: 'unfinished\n---\n",
		"---\nname: demo\n",
	} {
		t.Run(header, func(t *testing.T) {
			root := t.TempDir()
			writeSkillIdentity(t, root, "folder", header)
			catalog, err := Skills("", root)
			if err != nil || len(catalog) != 1 {
				t.Fatalf("catalog=%+v error=%v", catalog, err)
			}
			command, err := Invoke(Supported(), catalog, "/skill:folder")
			if !errors.Is(err, ErrSkillUnavailable) || command != "" {
				t.Fatalf("Invoke=%q %v, want unavailable", command, err)
			}
		})
	}
}

func TestRuntimeSkillCommandIdentityAmbiguous(t *testing.T) {
	for _, tt := range []struct {
		name, secondName, secondHeader string
	}{
		{"same command", "other", "---\nname: demo\n---\n"},
		{"folder alias collision", "demo", "---\nname: other\n---\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			writeSkillIdentity(t, root, "folder", "---\nname: demo\n---\n")
			writeSkillIdentity(t, root, tt.secondName, tt.secondHeader)
			catalog, err := Skills("", root)
			if err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"/skill:folder", "/skill:demo"} {
				command, err := Invoke(Supported(), catalog, name)
				// A unique folder can select an alias when only the alias's
				// spelling collides with another folder, not its command.
				if tt.name == "folder alias collision" && name == "/skill:folder" {
					if err != nil || command != "/demo" {
						t.Fatalf("Invoke(%q)=%q %v", name, command, err)
					}
					continue
				}
				if !errors.Is(err, ErrSkillAmbiguous) || command != "" {
					t.Fatalf("Invoke(%q)=%q %v, want ambiguous", name, command, err)
				}
			}
		})
	}
}

func TestRuntimeSkillCommandIdentityDispatchOnce(t *testing.T) {
	receipt := filepath.Join(t.TempDir(), "prompts")
	t.Setenv("SNOW_TEST_PROMPT_RECEIPT", receipt)
	project := t.TempDir()
	writeSkillIdentity(t, project, "folder", "---\nname: demo\ndescription: demo\n---\n")
	staged, err := RestrictProjectSkill(filepath.Join(project, "folder"))
	if err != nil {
		t.Fatal(err)
	}
	h := newConversationHarness(t, "conversation-skills", staged)
	sendConversation(t, h.c, api.ChatInput{Kind: api.ChatInputMessage, Text: "ordinary request"})
	waitConversation(t, h.c, func(s api.ChatSnapshot) bool { return s.Turn == 1 && !s.Running })
	sendConversation(t, h.c, api.ChatInput{Kind: api.ChatInputMessage, Text: "/skill:folder"})
	waitConversation(t, h.c, func(s api.ChatSnapshot) bool { return s.Turn == 2 && !s.Running })
	data, err := os.ReadFile(receipt)
	if err != nil || string(data) != "ordinary request\n/snow-project:demo\n" {
		t.Fatalf("runtime prompts=%q %v", data, err)
	}
}
