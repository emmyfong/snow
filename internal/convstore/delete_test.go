package convstore

import (
	"errors"
	"os"
	"testing"
)

func TestDeleteRemovesFile(t *testing.T) {
	s, id := closedChat(t)
	if err := s.Delete(id); err != nil {
		t.Fatal(err)
	}
	path, err := s.Path(id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("deleted file: %v", err)
	}
}

func TestDeleteRefusesLiveWriter(t *testing.T) {
	s, id := closedChat(t)
	w, err := s.Writer(id)
	if err != nil {
		t.Fatal(err)
	}
	err = s.Delete(id)
	if closeErr := w.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	if !errors.Is(err, ErrInUse) {
		t.Fatalf("Delete: %v, want ErrInUse", err)
	}
	if _, err := s.Load(id); err != nil {
		t.Fatal(err)
	}
}

func TestDeleteMissing(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Delete("missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Delete: %v, want ErrNotFound", err)
	}
}

func TestDeleteBadID(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Delete("../outside"); !errors.Is(err, ErrBadID) {
		t.Fatalf("Delete: %v, want ErrBadID", err)
	}
}

func closedChat(t *testing.T) (*Store, string) {
	t.Helper()
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w, err := s.Create(Meta{})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return s, w.ID()
}
