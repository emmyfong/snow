package files

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// EditorWriter serializes revision checks and replacements for one Snow server.
type EditorWriter struct{ mu sync.Mutex }

// Save replaces a file with its edited contents and returns the new disk hash.
// Other programs do not share the lock and can write between the final check and rename.
func (w *EditorWriter) Save(root *os.Root, path, base string, text []byte) (hash string, err error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	data, err := SaveBytes(root, path, base, text)
	if err != nil {
		return "", err
	}
	// Resolve links before replacing the directory entry so a save preserves the link itself.
	folder, err := filepath.EvalSymlinks(root.Name())
	if err != nil {
		return "", fmt.Errorf("resolve viewer folder: %w", err)
	}
	target, err := filepath.EvalSymlinks(filepath.Join(folder, path))
	if err != nil {
		return "", fmt.Errorf("resolve file: %w", err)
	}
	rel, err := filepath.Rel(folder, target)
	if err != nil || !filepath.IsLocal(rel) {
		return "", errors.New("file is outside the viewer folder")
	}
	dir, err := root.OpenRoot(filepath.Dir(rel))
	if err != nil {
		return "", fmt.Errorf("open file directory: %w", err)
	}
	defer func() { err = errors.Join(err, dir.Close()) }()
	name := filepath.Base(rel)
	info, err := dir.Stat(name)
	if err != nil {
		return "", fmt.Errorf("inspect file before save: %w", err)
	}
	tmp := ".snow-edit-" + rand.Text()
	f, err := dir.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", fmt.Errorf("create temporary file: %w", err)
	}
	renamed := false
	defer func() {
		if !renamed {
			err = errors.Join(err, dir.Remove(tmp))
		}
	}()
	_, err = f.Write(data)
	if err == nil {
		err = f.Chmod(info.Mode().Perm())
	}
	if err == nil {
		err = f.Sync()
	}
	err = errors.Join(err, f.Close())
	if err != nil {
		return "", fmt.Errorf("write temporary file: %w", err)
	}
	current, err := ReadEditable(dir, name)
	if errors.Is(err, os.ErrNotExist) || err == nil && current.Hash != base {
		return "", ErrChangedOnDisk
	}
	if err != nil {
		return "", err
	}
	if err = dir.Rename(tmp, name); err != nil {
		return "", fmt.Errorf("replace file: %w", err)
	}
	renamed = true
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:]), nil
}
