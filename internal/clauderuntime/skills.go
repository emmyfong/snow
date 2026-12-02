package clauderuntime

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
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
			description, err := readSkillHeader(filepath.Join(dir, e.Name()))
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, fmt.Errorf("read skill %s: %w", e.Name(), err)
			}
			skills = append(skills, Skill{
				Name: e.Name(), Source: dir, Description: description, State: SkillInstalled,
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

// readSkillHeader reads description from a SKILL.md front matter. It reads
// the top of the file only, never the whole skill.
func readSkillHeader(dir string) (description string, err error) {
	name := filepath.Join(dir, "SKILL.md")
	info, err := os.Lstat(name)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("skill header is not a regular file: %s", name)
	}
	f, err := os.Open(name)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	scanner := bufio.NewScanner(io.LimitReader(f, maxSkillHeader))
	scanner.Buffer(make([]byte, 0, 4096), maxSkillHeader)
	description = ""
	inFront := false
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "---" {
			if inFront {
				break
			}
			inFront = true
			continue
		}
		if !inFront {
			break
		}
		key, value, ok := strings.Cut(line, ":")
		if ok && strings.TrimSpace(key) == "description" {
			description = strings.Trim(strings.TrimSpace(value), `"'`)
		}
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	return description, nil
}

// Invoke returns the command that invokes name in the runtime. It accepts
// "/skill:name" or "skill:name". It returns ErrSkillUnavailable for a runtime
// without a verified invocation path or a name that is not in skills, and
// ErrSkillAmbiguous when two skills share the name.
func Invoke(caps Capabilities, skills []Skill, name string) (string, error) {
	if caps.Version != ReferenceVersion {
		return "", fmt.Errorf("%w: runtime version %q", ErrSkillUnavailable, caps.Version)
	}
	name = strings.TrimPrefix(name, "/skill:")
	name = strings.TrimPrefix(name, "skill:")
	if err := validSkillName(name); err != nil {
		return "", err
	}
	found := 0
	for _, s := range skills {
		if s.Name == name {
			found++
		}
	}
	switch {
	case found == 0:
		return "", fmt.Errorf("%w: no skill named %q", ErrSkillUnavailable, name)
	case found > 1:
		return "", fmt.Errorf("%w: %d skills named %q", ErrSkillAmbiguous, found, name)
	}
	return "/" + name, nil
}

// validSkillName reports whether name is one skill folder name.
func validSkillName(name string) error {
	if name == "" || name == "." || name == ".." || strings.HasPrefix(name, ".") || strings.ContainsAny(name, "/\\\x00\r\n\t ") {
		return fmt.Errorf("%w: %q", ErrSkillName, name)
	}
	return nil
}
