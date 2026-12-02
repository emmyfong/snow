package skills

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"unicode/utf8"
)

// FileDiff is one file that differs between a project copy and the global skill.
type FileDiff struct {
	Path   string
	Kind   string
	Before string
	After  string
}

// BackupRoot returns the folder where explicit replacements keep old copies.
func BackupRoot() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find backup home: %w", err)
	}
	return filepath.Join(home, ".snow", "skill-backups"), nil
}

// Diff lists changed files, with project text before and global text after.
func Diff(copyDir, globalDir string) ([]FileDiff, error) {
	before, err := readTree(copyDir)
	if err != nil {
		return nil, err
	}
	after, err := readTree(globalDir)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(before)+len(after))
	for name := range before {
		names = append(names, name)
	}
	for name := range after {
		if _, ok := before[name]; !ok {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	var out []FileDiff
	for _, name := range names {
		a, haveA := before[name]
		b, haveB := after[name]
		if haveA && haveB && bytes.Equal(a.data, b.data) {
			continue
		}
		d := FileDiff{Path: name, Kind: "changed", Before: string(a.data), After: string(b.data)}
		if !haveA {
			d.Kind = "added"
		}
		if !haveB {
			d.Kind = "removed"
		}
		if bytes.IndexByte(a.data, 0) >= 0 || bytes.IndexByte(b.data, 0) >= 0 || !utf8.Valid(a.data) || !utf8.Valid(b.data) {
			d.Kind = "binary"
			d.Before, d.After = "", ""
		}
		out = append(out, d)
	}
	return out, nil
}

// Fingerprint identifies all files and bytes in the two reviewed folders.
// A new fingerprint is required before an explicit replacement.
func Fingerprint(copyDir, globalDir string) ([32]byte, error) {
	var data []byte
	for _, dir := range []string{copyDir, globalDir} {
		files, err := readTree(dir)
		if err != nil {
			return [32]byte{}, err
		}
		names := make([]string, 0, len(files))
		for name := range files {
			names = append(names, name)
		}
		slices.Sort(names)
		data = binary.AppendUvarint(data, uint64(len(names)))
		for _, name := range names {
			data = binary.AppendUvarint(data, uint64(len(name)))
			data = append(data, name...)
			data = binary.AppendUvarint(data, uint64(len(files[name].data)))
			data = append(data, files[name].data...)
		}
	}
	return sha256.Sum256(data), nil
}
func readTree(dir string) (map[string]file, error) {
	if err := CheckFolders(filepath.Dir(dir), dir); err != nil {
		return nil, err
	}
	files, reason, err := tree(dir)
	if err != nil {
		return nil, fmt.Errorf("read skill tree: %w", err)
	}
	if reason != "" {
		return nil, fmt.Errorf("read skill tree: %s", reason)
	}
	return files, nil
}
