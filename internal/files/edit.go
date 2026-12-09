package files

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"unicode/utf8"

	"github.com/emmyfong/snow/pkg/api"
)

// MaxEditBytes bounds both source files and saved file contents.
const MaxEditBytes = api.MaxEditBytes

// Editable is a full file revision. Text uses LF regardless of the disk line ending.
type Editable struct {
	Text           []byte
	Hash, ReadOnly string
	CRLF           bool
}

// ReadEditable reads a regular file inside root and normalizes its line endings.
func ReadEditable(root *os.Root, path string) (Editable, error) {
	info, err := root.Stat(path)
	if err != nil {
		return Editable{}, fmt.Errorf("inspect file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return Editable{ReadOnly: "Not a regular file"}, nil
	}
	if info.Size() > MaxEditBytes {
		return Editable{ReadOnly: "File is larger than 512 KiB"}, nil
	}
	f, err := root.Open(path)
	if err != nil {
		return Editable{}, fmt.Errorf("open file: %w", err)
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxEditBytes+1))
	closeErr := f.Close()
	if err != nil {
		return Editable{}, fmt.Errorf("read file: %w", err)
	}
	if closeErr != nil {
		return Editable{}, fmt.Errorf("close file: %w", closeErr)
	}
	if len(data) > MaxEditBytes {
		return Editable{ReadOnly: "File is larger than 512 KiB"}, nil
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return Editable{ReadOnly: "Binary file"}, nil
	}
	if !utf8.Valid(data) {
		return Editable{ReadOnly: "Not UTF-8 text"}, nil
	}
	count := bytes.Count(data, []byte("\r\n"))
	if count > 0 && bytes.Count(data, []byte("\n")) != count {
		return Editable{ReadOnly: "Mixed line endings"}, nil
	}
	hash := sha256.Sum256(data)
	return Editable{Text: bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n")), Hash: hex.EncodeToString(hash[:]), CRLF: count != 0}, nil
}
