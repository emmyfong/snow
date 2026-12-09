package api

import (
	"bytes"
	"testing"
)

func TestEditableTextFitsFrame(t *testing.T) {
	text := bytes.Repeat([]byte("<"), 512<<10)
	for _, msg := range []Message{&FileText{Text: text}, &FileSave{Text: text}} {
		var wire bytes.Buffer
		if err := WriteFrame(&wire, msg); err != nil {
			t.Fatal(err)
		}
		result, err := ReadFrame(&wire)
		if err != nil {
			t.Fatal(err)
		}
		var got []byte
		switch m := result.(type) {
		case *FileText:
			got = m.Text
		case *FileSave:
			got = m.Text
		}
		if !bytes.Equal(got, text) {
			t.Fatal("file contents changed during frame round trip")
		}
	}
}
