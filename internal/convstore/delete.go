package convstore

import (
	"errors"
	"fmt"
	"os"
)

// Delete removes the saved conversation. It refuses an ID with a live
// writer and leaves any external runtime's data alone.
func (s *Store) Delete(id string) error {
	path, err := s.Path(id)
	if err != nil {
		return err
	}
	if err := s.claim(id); err != nil {
		return err
	}
	defer s.release(id)
	info, err := os.Lstat(path)
	if err == nil {
		if info.IsDir() {
			return fmt.Errorf("delete conversation %s: path is a directory", id)
		}
		err = os.Remove(path)
	}
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	if err != nil {
		return fmt.Errorf("delete conversation %s: %w", id, err)
	}
	return nil
}
