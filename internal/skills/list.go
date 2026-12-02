package skills

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Row is one skill name, found in the global folder, the project folder, or
// both.
type Row struct {
	Name      string
	InGlobal  bool
	InProject bool
	Status    Status
	Reason    string // set only on a row the list cannot read in full
}

// Rows lists the skills of global and project, sorted by name. A missing
// folder is an empty list. A skill is a folder with a SKILL.md file. A folder
// whose name starts with a dot is skipped.
func Rows(global, project string) ([]Row, error) {
	haveGlobal, err := names(global)
	if err != nil {
		return nil, fmt.Errorf("list global skills: %w", err)
	}
	haveProject, err := names(project)
	if err != nil {
		return nil, fmt.Errorf("list project skills: %w", err)
	}
	all := make([]string, 0, len(haveGlobal)+len(haveProject))
	for name := range haveGlobal {
		all = append(all, name)
	}
	for name := range haveProject {
		if !haveGlobal[name] {
			all = append(all, name)
		}
	}
	slices.Sort(all)

	rows := make([]Row, 0, len(all))
	for _, name := range all {
		row := Row{Name: name, InGlobal: haveGlobal[name], InProject: haveProject[name]}
		switch {
		case row.InGlobal && row.InProject:
			status, reason, err := compare(filepath.Join(global, name), filepath.Join(project, name))
			if err != nil {
				return nil, fmt.Errorf("compare skill %s: %w", name, err)
			}
			row.Status, row.Reason = status, reason
		case row.InProject:
			row.Status = ProjectOnly
		default:
			row.Status = NotCopied
		}
		if row.Reason == "" && (!row.InGlobal || !row.InProject) {
			root := project
			if row.InGlobal {
				root = global
			}
			_, reason, err := tree(filepath.Join(root, name))
			if err != nil {
				return nil, fmt.Errorf("read skill %s: %w", name, err)
			}
			if reason != "" {
				row.Status = ""
				row.Reason = reason
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// names returns the skill folder names in dir. A missing folder is empty.
func names(dir string) (map[string]bool, error) {
	out := map[string]bool{}
	if dir == "" {
		return out, nil
	}
	if err := checkFolderLinks(dir); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		fi, err := os.Lstat(filepath.Join(dir, e.Name(), "SKILL.md"))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !fi.Mode().IsRegular() && fi.Mode()&fs.ModeSymlink == 0 {
			continue
		}
		out[e.Name()] = true
	}
	return out, nil
}

// compare returns the status of a skill in both folders. A folder the list
// cannot read in full gives a reason and no status.
func compare(global, project string) (Status, string, error) {
	before, reason, err := tree(global)
	if err != nil {
		return "", "", err
	}
	if reason != "" {
		return "", reason, nil
	}
	after, reason, err := tree(project)
	if err != nil {
		return "", "", err
	}
	if reason != "" {
		return "", reason, nil
	}
	if len(before) != len(after) {
		return DiffersFromGlobal, "", nil
	}
	for path, a := range before {
		b, ok := after[path]
		if !ok || a.size != b.size || !bytes.Equal(a.data, b.data) {
			return DiffersFromGlobal, "", nil
		}
	}
	return SameAsGlobal, "", nil
}

// file is one file of a skill folder.
type file struct {
	size int64
	data []byte
}

// tree reads a skill folder. A symbolic link or an unreadable file gives a
// reason and stops the read, so nothing is read through the link.
func tree(dir string) (map[string]file, string, error) {
	files := map[string]file{}
	reason := ""
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == dir {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			reason = "symbolic link: " + rel
			return fs.SkipAll
		case d.IsDir():
			return nil
		case !d.Type().IsRegular():
			reason = "not a regular file: " + rel
			return fs.SkipAll
		}
		data, err := os.ReadFile(path)
		if err != nil {
			reason = "cannot read " + rel + ": " + err.Error()
			return fs.SkipAll
		}
		files[rel] = file{size: int64(len(data)), data: data}
		return nil
	})
	if err != nil {
		return nil, "", err
	}
	return files, reason, nil
}
