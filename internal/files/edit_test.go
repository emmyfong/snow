package files

import (
	"bytes"
	"errors"
	"os"
	"testing"
)

func TestFileTextEditable(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	})
	for _, tc := range []struct {
		name   string
		data   []byte
		reason string
		crlf   bool
	}{
		{"lf", []byte("abc\n"), "", false}, {"crlf", []byte("abc\r\n"), "", true}, {"mixed", []byte("abc\r\nx\n"), "Mixed line endings", false}, {"binary", []byte{0}, "Binary file", false}, {"utf8", []byte{0xff}, "Not UTF-8 text", false}, {"large", bytes.Repeat([]byte{'a'}, MaxEditBytes+1), "File is larger than 512 KiB", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := root.WriteFile("source", tc.data, 0600); err != nil {
				t.Fatal(err)
			}
			got, err := ReadEditable(root, "source")
			if err != nil {
				t.Fatal(err)
			}
			if got.ReadOnly != tc.reason || got.CRLF != tc.crlf {
				t.Fatalf("unexpected file metadata: %q %t", got.ReadOnly, got.CRLF)
			}
			if tc.reason == "" && (string(got.Text) != "abc\n" || len(got.Hash) != 64) {
				t.Fatalf("unexpected text/hash %q %s", got.Text, got.Hash)
			}
		})
	}
}

func TestSaveBytesChecksRevision(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := root.WriteFile("x", []byte("first\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	loaded, err := ReadEditable(root, "x")
	if err != nil {
		t.Fatal(err)
	}
	got, err := SaveBytes(root, "x", loaded.Hash, []byte("second\n"))
	if err != nil || string(got) != "second\r\n" {
		t.Fatalf("save bytes %q, %v", got, err)
	}
	if err := root.WriteFile("x", []byte("external"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := SaveBytes(root, "x", loaded.Hash, got); !errors.Is(err, ErrChangedOnDisk) {
		t.Fatalf("stale save: %v", err)
	}
	if err := root.Remove("x"); err != nil {
		t.Fatal(err)
	}
	if _, err := SaveBytes(root, "x", loaded.Hash, got); !errors.Is(err, ErrChangedOnDisk) {
		t.Fatalf("missing source: %v", err)
	}
}
