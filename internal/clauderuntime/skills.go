package clauderuntime

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v4"
)

// SkillState is what a runtime reports about a skill.
type SkillState string

const (
	// SkillInstalled means the skill is in a folder the runtime reads.
	SkillInstalled SkillState = "installed"
	// SkillEnabled means the runtime reports the skill as enabled.
	SkillEnabled SkillState = "enabled"
	// SkillObservedUse means the runtime reported using the skill.
	SkillObservedUse SkillState = "observed use"
	// SkillUnsupported means the runtime reports that it does not load the
	// skill.
	SkillUnsupported SkillState = "unsupported"
	// SkillUnknown means the runtime does not report the state.
	SkillUnknown SkillState = "unknown"
)

// StateOrUnknown returns s, or SkillUnknown when s is not one of the five
// state words.
func (s SkillState) StateOrUnknown() SkillState {
	switch s {
	case SkillInstalled, SkillEnabled, SkillObservedUse, SkillUnsupported, SkillUnknown:
		return s
	}
	return SkillUnknown
}

// Skill is one skill a runtime reports.
type Skill struct {
	Name        string     // the skill folder's name
	CommandName string     // the runtime command name; empty when it cannot be resolved safely
	Namespace   string     // explicit plugin namespace, if any
	Source      string     // the skills folder that holds it
	Description string     // from the SKILL.md front matter, or ""
	State       SkillState // what the runtime reports
}

// Errors for Invoke.
var (
	// ErrSkillUnavailable is returned when the runtime has no verified
	// invocation path, or the name is not in the list.
	ErrSkillUnavailable = errors.New("clauderuntime: the skill is unavailable")
	// ErrSkillAmbiguous is returned when two skills share the name.
	ErrSkillAmbiguous = errors.New("clauderuntime: two skills share the name")
	// ErrSkillName is returned for a name that is not one skill folder name.
	ErrSkillName = errors.New("clauderuntime: invalid skill name")
)

// maxSkillHeader bounds the part of SKILL.md read for its front matter.
const maxSkillHeader = 64 << 10

// SkillDir returns the folder a connection reads for its skills. A WSL
// ConfigDir is a path inside its distribution, so the caller must not read it
// as a Windows path.
func SkillDir(p Profile) string {
	if p.Distro != "" {
		return path.Join(p.ConfigDir, "skills")
	}
	return filepath.Join(p.ConfigDir, "skills")
}

// Skills lists the skills in the connection folder and the project folder,
// sorted by name and then source. The caller maps a WSL folder to its OS path.
// A missing folder is empty, not an error. A folder with no SKILL.md is not a
// skill.
func Skills(connectionDir, projectDir string) ([]Skill, error) {
	var skills []Skill
	for _, dir := range []string{connectionDir, projectDir} {
		if dir == "" {
			continue
		}
		entries, err := os.ReadDir(dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read skills folder %s: %w", dir, err)
		}
		for _, e := range entries {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			command, description, err := readSkillHeader(filepath.Join(dir, e.Name()))
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, fmt.Errorf("read skill %s: %w", e.Name(), err)
			}
			skills = append(skills, Skill{
				Name: e.Name(), CommandName: command, Source: dir, Description: description, State: SkillInstalled,
			})
		}
	}
	slices.SortFunc(skills, func(a, b Skill) int {
		if c := strings.Compare(a.Name, b.Name); c != 0 {
			return c
		}
		return strings.Compare(a.Source, b.Source)
	})
	return skills, nil
}

// readSkillHeader reads command identity and description from front matter.
// An unresolved header keeps the folder listed but cannot authorize dispatch.
func readSkillHeader(dir string) (command, description string, err error) {
	name := filepath.Join(dir, "SKILL.md")
	info, err := os.Lstat(name)
	if err != nil {
		return "", "", err
	}
	if !info.Mode().IsRegular() {
		return "", "", fmt.Errorf("skill header is not a regular file: %s", name)
	}
	f, err := os.Open(name)
	if err != nil {
		return "", "", err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	data, err := io.ReadAll(io.LimitReader(f, maxSkillHeader))
	if err != nil {
		return "", "", err
	}
	fields, _, err := skillMetadata(data)
	if err != nil {
		return "", "", nil
	}
	command = skillCommandName(filepath.Base(dir), fields)
	description, _ = fields["description"].(string)
	return command, description, nil
}

func skillMetadata(data []byte) (map[string]any, []byte, error) {
	first, rest, _ := bytes.Cut(data, []byte("\n"))
	if string(bytes.TrimSuffix(first, []byte("\r"))) != "---" {
		return nil, data, nil
	}
	for remaining := rest; len(remaining) > 0; {
		line, next, _ := bytes.Cut(remaining, []byte("\n"))
		headerSize := len(rest) - len(remaining)
		if len(first)+headerSize+len(line)+1 > maxSkillHeader {
			break
		}
		if string(bytes.TrimSuffix(line, []byte("\r"))) == "---" {
			var fields map[string]any
			if err := yaml.Unmarshal(rest[:headerSize], &fields); err != nil {
				return nil, nil, fmt.Errorf("read skill front matter: %w", err)
			}
			return fields, next, nil
		}
		remaining = next
	}
	return nil, nil, errors.New("skill front matter is unterminated or too large")
}

func skillCommandName(folder string, fields map[string]any) string {
	command := folder
	if value, present := fields["name"]; present {
		command, _ = value.(string)
	}
	if validCommandName(command) != nil {
		return ""
	}
	return command
}

// Invoke returns the command that invokes name in the runtime. It accepts
// "/skill:name" or "skill:name", using the folder key or runtime command name.
// It returns ErrSkillUnavailable for an unresolved command and ErrSkillAmbiguous
// when the selection or its command target identifies more than one source.
func Invoke(caps Capabilities, skills []Skill, name string) (string, error) {
	if caps.Version != ReferenceVersion {
		return "", fmt.Errorf("%w: runtime version %q", ErrSkillUnavailable, caps.Version)
	}
	name = strings.TrimPrefix(name, "/skill:")
	name = strings.TrimPrefix(name, "skill:")
	if err := validSkillName(name); err != nil {
		return "", err
	}
	var matches []Skill
	for _, s := range skills {
		if s.Name == name || s.CommandName == name {
			matches = append(matches, s)
		}
	}
	switch {
	case len(matches) == 0:
		return "", fmt.Errorf("%w: no skill named %q", ErrSkillUnavailable, name)
	case len(matches) > 1:
		return "", fmt.Errorf("%w: %d skills named %q", ErrSkillAmbiguous, len(matches), name)
	}
	skill := matches[0]
	command := skill.CommandName
	if validCommandName(command) != nil {
		return "", fmt.Errorf("%w: skill %q has no valid command name", ErrSkillUnavailable, matches[0].Name)
	}
	found := 0
	for _, s := range skills {
		if s.CommandName == command && s.Namespace == skill.Namespace {
			found++
		}
	}
	if found > 1 {
		return "", fmt.Errorf("%w: %d skills use command %q", ErrSkillAmbiguous, found, command)
	}
	if skill.Namespace != "" {
		command = skill.Namespace + ":" + command
	}
	return "/" + command, nil
}

func validCommandName(name string) error {
	if err := validSkillName(name); err != nil {
		return err
	}
	if strings.ContainsAny(name, "[](),:<>") || strings.ContainsFunc(name, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return fmt.Errorf("%w: %q", ErrSkillName, name)
	}
	return nil
}

// validSkillName reports whether name is one skill folder name.
func validSkillName(name string) error {
	if name == "" || name == "." || name == ".." || strings.HasPrefix(name, ".") || strings.ContainsAny(name, "/\\\x00\r\n\t ") {
		return fmt.Errorf("%w: %q", ErrSkillName, name)
	}
	return nil
}
