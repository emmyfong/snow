package files

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"unicode/utf8"
)

// ErrChangedOnDisk means the file no longer matches the revision the editor loaded.
var ErrChangedOnDisk = errors.New("file changed on disk")

// SaveBytes validates the base revision and restores its on-disk line endings.
func SaveBytes(root *os.Root, path, base string, text []byte) ([]byte, error) {
	if len(text) > MaxEditBytes || !utf8.Valid(text) || bytes.IndexByte(text, 0) >= 0 {
		return nil, errors.New("cannot save this file as editable UTF-8 text")
	}
	current, err := ReadEditable(root, path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrChangedOnDisk
	}
	if err != nil {
		return nil, fmt.Errorf("check current revision: %w", err)
	}
	if current.ReadOnly != "" || base == "" || current.Hash != base {
		return nil, ErrChangedOnDisk
	}
	if current.CRLF {
		text = bytes.ReplaceAll(text, []byte("\n"), []byte("\r\n"))
	}
	if len(text) > MaxEditBytes {
		return nil, errors.New("file is larger than 512 KiB")
	}
	return text, nil
}
