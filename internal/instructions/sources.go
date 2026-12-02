// Package instructions reports the instruction files a supported runtime may
// load for a project. It reads metadata only. It never returns file contents,
// so a caller cannot send a runtime-loaded file to the runtime twice.
//
// Only Claude Code's documented memory files are reported: the project's
// CLAUDE.md, .claude/CLAUDE.md, and CLAUDE.local.md, the project's
// .claude/rules/*.md, and the Snow connection's CLAUDE.md. AGENTS.md is not a
// Claude Code memory file, so it is not a source. A file the runtime reports
// loading is observed. Every other file is discovered.
package instructions

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// State is what Snow knows about a runtime loading a source.
type State string

const (
	// Discovered means Snow found the file. The runtime may load it.
	Discovered State = "discovered"
	// Observed means the runtime reported loading the file.
	Observed State = "observed"
	// Unavailable means Snow cannot read the file.
	Unavailable State = "unavailable"
)

// Scope is where an instruction source applies.
type Scope string

const (
	// Project means the source is in the project folder.
	Project Scope = "project"
	// User means the source is in the Snow connection's config folder.
	User Scope = "user"
)

// Source is one instruction file. It holds metadata only.
type Source struct {
	Path       string // the path in the form the user sees
	OSPath     string // the path Snow reads
	Scope      Scope
	State      State
	Precedence int       // load order, lowest first
	Size       int64     // bytes, for change detection
	ModTime    time.Time // for change detection
	Reason     string    // why Unavailable, or ""
}

// Options selects the folder and the runtime's report.
type Options struct {
	Folder    string                 // the project folder, in the form the user sees
	ConfigDir string                 // the Snow connection's config folder, or ""
	Resolve   func(string) string    // maps a user path to the path Snow reads; nil keeps it
	Join      func(...string) string // joins paths in the runtime's filesystem
	Observed  []string               // paths the runtime reported loading, in either form
}

// Sources returns the instruction files for opts, in load order. A missing
// file is not a source. Sources stats each file and never reads its contents.
func Sources(opts Options) ([]Source, error) {
	if opts.Folder == "" {
		return nil, errors.New("instructions: no project folder")
	}
	resolve := opts.Resolve
	if resolve == nil {
		resolve = func(p string) string { return p }
	}
	join := opts.Join
	if join == nil {
		join = filepath.Join
	}
	var sources []Source
	add := func(path string, scope Scope) {
		s, ok := readSource(opts.Observed, resolve, path, scope)
		if ok {
			sources = append(sources, s)
		}
	}

	if opts.ConfigDir != "" {
		add(join(opts.ConfigDir, "CLAUDE.md"), User)
	}
	add(join(opts.Folder, "CLAUDE.md"), Project)
	add(join(opts.Folder, ".claude", "CLAUDE.md"), Project)
	add(join(opts.Folder, "CLAUDE.local.md"), Project)

	rules := join(opts.Folder, ".claude", "rules")
	entries, err := os.ReadDir(resolve(rules))
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		// A rules folder Snow cannot read is itself the unavailable source,
		// so the caller shows why the rules are missing.
		sources = append(sources, Source{
			Path: rules, OSPath: resolve(rules), Scope: Project,
			State: Unavailable, Reason: err.Error(),
		})
	default:
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
				continue
			}
			names = append(names, e.Name())
		}
		sort.Strings(names)
		for _, name := range names {
			add(join(rules, name), Project)
		}
	}

	for i := range sources {
		sources[i].Precedence = i
	}
	return sources, nil
}

// readSource stats path. It returns false when the file does not exist. It
// never opens the file, so no content can reach a caller.
func readSource(observed []string, resolve func(string) string, path string, scope Scope) (Source, bool) {
	s := Source{Path: path, OSPath: resolve(path), Scope: scope}
	fi, err := os.Stat(s.OSPath)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return Source{}, false
	case err != nil:
		s.State, s.Reason = Unavailable, err.Error()
	case !fi.Mode().IsRegular():
		s.State, s.Reason = Unavailable, "not a regular file"
	default:
		s.State, s.Size, s.ModTime = Discovered, fi.Size(), fi.ModTime()
	}
	if s.State != Unavailable && isObserved(observed, s.Path, s.OSPath) {
		s.State = Observed
	}
	return s, true
}

// isObserved reports whether one of paths is in the runtime's report.
func isObserved(observed []string, paths ...string) bool {
	for _, want := range observed {
		for _, have := range paths {
			if want == have {
				return true
			}
		}
	}
	return false
}

// String names a source for a log line or an error.
func (s Source) String() string {
	if s.Reason != "" {
		return fmt.Sprintf("%s (%s: %s)", s.Path, s.State, s.Reason)
	}
	return fmt.Sprintf("%s (%s)", s.Path, s.State)
}
