//go:build !windows

package files

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSavePreservesLinkedFileAndMode(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := root.WriteFile("source", []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := root.Chmod("source", 0750); err != nil {
		t.Fatal(err)
	}
	if err := root.Symlink("source", "link"); err != nil {
		t.Fatal(err)
	}
	doc, err := ReadEditable(root, "link")
	if err != nil {
		t.Fatal(err)
	}
	var writer EditorWriter
	if _, err := writer.Save(root, "link", doc.Hash, []byte("edited")); err != nil {
		t.Fatal(err)
	}
	if target, err := root.Readlink("link"); err != nil || target != "source" {
		t.Fatalf("link %q, %v", target, err)
	}
	stat, err := root.Stat("source")
	if err != nil || stat.Mode().Perm() != 0750 {
		t.Fatalf("file mode changed: %v, %v", stat, err)
	}
	outside := filepath.Join(t.TempDir(), "external")
	if err := os.WriteFile(outside, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "outside")); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Save(root, "outside", doc.Hash, []byte("edited")); err == nil {
		t.Fatal("replaced outside file")
	}
	bytes, err := os.ReadFile(outside)
	if err != nil || string(bytes) != "original" {
		t.Fatalf("outside file %q, %v", bytes, err)
	}
}
