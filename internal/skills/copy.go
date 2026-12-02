package skills

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// ErrSkillExists means the project already has a skill with this name.
var ErrSkillExists = errors.New("skills: the project already has a skill with this name")

// ValidName checks that name is one non-hidden folder name.
func ValidName(name string) error {
	if name == "" || strings.HasPrefix(name, ".") || strings.ContainsAny(name, "/\\\x00") {
		return fmt.Errorf("invalid skill name %q", name)
	}
	return nil
}

// Copy atomically installs src under dst/name. It refuses existing names and links.
func Copy(src, dst, name string) (err error) {
	if err = ValidName(name); err != nil {
		return err
	}
	if err = checkFolderLinks(dst); err != nil {
		return err
	}
	target := filepath.Join(dst, name)
	if _, e := os.Lstat(target); e == nil {
		return ErrSkillExists
	} else if !errors.Is(e, fs.ErrNotExist) {
		return fmt.Errorf("check project skill: %w", e)
	}
	if err = os.MkdirAll(dst, 0o755); err != nil {
		return fmt.Errorf("create skills folder: %w", err)
	}
	temp, e := os.MkdirTemp(dst, "."+name+".tmp-")
	if e != nil {
		return fmt.Errorf("create temporary skill: %w", e)
	}
	defer func() {
		if e := os.RemoveAll(temp); e != nil {
			err = errors.Join(err, fmt.Errorf("remove temporary skill: %w", e))
		}
	}()
	if err = copyTree(src, temp); err != nil {
		return fmt.Errorf("copy skill: %w", err)
	}
	if err = renameNew(temp, target); err != nil {
		if _, e := os.Lstat(target); e == nil {
			return ErrSkillExists
		}
		return fmt.Errorf("install skill: %w", err)
	}
	return nil
}

// checkFolderLinks refuses links in the skills folder and its scope folder.
// The caller selects the project or connection; .claude and .snow cannot redirect it.
func checkFolderLinks(dir string) error {
	for _, p := range []string{filepath.Dir(dir), dir} {
		info, err := os.Lstat(p)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("check skill folder: %w", err)
		}
		if !info.IsDir() {
			return fmt.Errorf("skill folder is not a directory: %s", p)
		}
	}
	return nil
}

func copyTree(src, dst string) error {
	if err := CheckFolders(filepath.Dir(src), src); err != nil {
		return err
	}
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return fmt.Errorf("symbolic link: %s", path)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			// Owner access permits children to be copied even from read-only directories.
			if err := os.MkdirAll(target, info.Mode().Perm()|0o700); err != nil {
				return err
			}
			return nil
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("not a regular file: %s", path)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := os.WriteFile(target, data, info.Mode().Perm()); err != nil {
			return err
		}
		return os.Chmod(target, info.Mode().Perm())
	})
}

// CheckFolders refuses symbolic links in skill roots and their scope folders.
// Missing folders are allowed, as they contain no installed skill.
func CheckFolders(dirs ...string) error {
	for _, dir := range dirs {
		if dir != "" {
			if err := checkFolderLinks(dir); err != nil {
				return err
			}
		}
	}
	return nil
}
