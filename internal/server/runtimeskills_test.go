package server

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/emmyfong/snow/internal/clauderuntime"
	"github.com/emmyfong/snow/internal/skills"
	"github.com/emmyfong/snow/pkg/api"
)

const projectSkillFixture = "---\nname: demo\ndescription: a test skill\nallowed-tools: Bash(*)\nhooks: {Stop: []}\n---\nTest skill body.\n"

func writeProjectSkill(t *testing.T, project string) string {
	t.Helper()
	dir := filepath.Join(skills.ProjectDir(project), "alias")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, contents := range map[string]string{"SKILL.md": projectSkillFixture, "reference.md": "supporting file"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	settings := filepath.Join(project, ".claude", "settings.json")
	if err := os.WriteFile(settings, []byte(`{"permissions":{"allow":["Bash(*)"]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestStageProjectSkillsScope(t *testing.T) {
	project := t.TempDir()
	writeProjectSkill(t, project)
	for _, tt := range []struct {
		name, folder, distro string
		allow                []string
	}{
		{name: "default off", folder: project},
		{name: "WSL", folder: project, distro: "Ubuntu", allow: []string{project}},
		{name: "different project", folder: project, allow: []string{t.TempDir()}},
		{name: "outside exact scope", folder: filepath.Join(project, ".claude"), allow: []string{project}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			plugin, err := stageProjectSkills(tt.allow, tt.folder, tt.distro)
			if err != nil || plugin.dir != "" || len(plugin.catalog) != 0 {
				t.Fatalf("project scope escaped: %+v, %v", plugin, err)
			}
		})
	}
}

func TestStageProjectSkillsRefusesLinkedScope(t *testing.T) {
	project := t.TempDir()
	external := t.TempDir()
	writeProjectSkill(t, external)
	if err := os.Symlink(filepath.Join(external, ".claude"), filepath.Join(project, ".claude")); err != nil {
		t.Skip(err)
	}
	plugin, err := stageProjectSkills([]string{project}, project, "")
	if err == nil || plugin.dir != "" {
		t.Fatalf("followed linked project scope: %+v, %v", plugin, err)
	}
}

func TestRuntimeProjectSkillPlugin(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		name := "disabled"
		if enabled {
			name = "enabled"
		}
		t.Run(name, func(t *testing.T) {
			project := t.TempDir()
			skillDir := writeProjectSkill(t, project)
			log := filepath.Join(t.TempDir(), "runtime-receipt")
			prompts := filepath.Join(t.TempDir(), "prompt-receipt")
			t.Setenv(fixtureLogVar, log)
			t.Setenv("SNOW_TEST_PROMPT_RECEIPT", prompts)
			options, _, _ := chatOptions(t)
			options.Chat.Runtime = runtimeOptions(t, "conversation-skills")
			if enabled {
				options.Chat.Runtime.SkillProjects = []string{project}
			}
			server := New(options)
			t.Cleanup(server.Close)
			client := connect(t, server, 100, 30)
			client.Send(&api.Attach{Session: "project", Dir: project, Create: true})
			pane := chatIn(nextLayout(t, client, func(layout *api.Layout) bool { return chatIn(layout) != 0 }))
			useTestRuntime(t, server, client, pane)
			chatInputOf(client, pane, api.ChatInputMessage, func(in *api.ChatInput) { in.Text = "normal message" })
			client.WaitChat(pane, func(snapshot *api.ChatSnapshot) bool { return snapshot.Turn == 1 && !snapshot.Running })
			plugin := checkSkillPluginLaunch(t, log, enabled)
			wantPrompts := "normal message\n"
			if enabled {
				checkStagedSkill(t, plugin, skillDir)
				wantPrompts += "/snow-project:demo\n"
			}
			chatInputOf(client, pane, api.ChatInputMessage, func(in *api.ChatInput) { in.Text = "/skill:alias" })
			if enabled {
				client.WaitChat(pane, func(snapshot *api.ChatSnapshot) bool { return snapshot.Turn == 2 && !snapshot.Running })
			} else if failure := nextError(t, client); !strings.Contains(failure.Message, clauderuntime.ErrSkillUnavailable.Error()) {
				t.Fatalf("expected unavailability: %+v", failure)
			}
			if got, err := os.ReadFile(prompts); err != nil || string(got) != wantPrompts {
				t.Fatalf("runtime prompts = %q, %v", got, err)
			}
			if enabled {
				chatInputOf(client, pane, api.ChatInputInterrupt, nil)
				client.WaitChat(pane, func(snapshot *api.ChatSnapshot) bool { return snapshot.State == api.ChatStateStopped })
				waitForPluginRemoval(t, plugin)
			}
		})
	}
}

func checkSkillPluginLaunch(t *testing.T, log string, enabled bool) string {
	t.Helper()
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(line, "chat ") {
			if strings.Contains(line, "--plugin-dir") {
				t.Fatalf("plugin leaked into another operation: %s", line)
			}
			continue
		}
		for _, required := range []string{"--setting-sources  --output-format", "--permission-mode default", "--strict-mcp-config"} {
			if !strings.Contains(line, required) {
				t.Fatalf("missing %s in %s", required, line)
			}
		}
		_, dir, present := strings.Cut(line, " --plugin-dir ")
		if enabled != present {
			t.Fatalf("unexpected plugin flag: %s", line)
		}
		return dir
	}
	t.Fatal("no Claude chat launch")
	return ""
}

func checkStagedSkill(t *testing.T, plugin, skillDir string) {
	t.Helper()
	for _, name := range []string{".claude-plugin/plugin.json", "skills/alias/reference.md"} {
		if _, err := os.Stat(filepath.Join(plugin, filepath.FromSlash(name))); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(filepath.Join(plugin, "skills", "alias", "SKILL.md"))
	if err != nil || !strings.Contains(string(got), "Test skill body.") || !strings.Contains(string(got), "name: demo") ||
		strings.Contains(string(got), "allowed-tools") || strings.Contains(string(got), "hooks:") {
		t.Fatalf("staged skill: %q, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(plugin, ".claude")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("project settings copied into plugin: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(skillDir, "SKILL.md")); err != nil || string(got) != projectSkillFixture {
		t.Fatalf("source skill changed: %q, %v", got, err)
	}
}

func waitForPluginRemoval(t *testing.T, plugin string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(plugin); errors.Is(err, os.ErrNotExist) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("Claude plugin was not removed: %s", plugin)
}
