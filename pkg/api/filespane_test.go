package api

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestFilesStateValidate(t *testing.T) {
	ok := FilesState{
		Folder:   "/src",
		Expanded: []string{"", "a"},
		Folders: []FilesFolder{{Path: "", Entries: []FilesEntry{
			{Name: "a", Path: "a", Dir: true},
			{Name: "b.go", Path: "b.go", Mark: "M"},
		}}},
		Selected: "b.go",
	}
	if err := ok.Validate(); err != nil {
		t.Fatalf("valid state: %v", err)
	}
	tests := map[string]FilesState{
		"escape":       {Folders: []FilesFolder{{Path: "../x"}}},
		"absolute":     {Folders: []FilesFolder{{Path: "", Entries: []FilesEntry{{Name: "b", Path: "/b"}}}}},
		"slash name":   {Folders: []FilesFolder{{Path: "", Entries: []FilesEntry{{Name: "a/b", Path: "a/b"}}}}},
		"long mark":    {Folders: []FilesFolder{{Path: "", Entries: []FilesEntry{{Name: "b", Path: "b", Mark: "MM"}}}}},
		"unknown mark": {Folders: []FilesFolder{{Path: "", Entries: []FilesEntry{{Name: "b", Path: "b", Mark: "Z"}}}}},
		"bad selected": {Selected: "/b"},
	}
	for name, st := range tests {
		if err := st.Validate(); !errors.Is(err, ErrInvalidSidePane) {
			t.Errorf("%s.Validate() = %v, want ErrInvalidSidePane", name, err)
		}
	}
}

func TestFilesErrorSourceWireCompatibility(t *testing.T) {
	for _, read := range []bool{false, true} {
		state := FilesState{Folder: "/src", Error: "original error text", ReadError: read}
		wire, err := NewSidePaneState(1, 1, &state)
		if err != nil {
			t.Fatal(err)
		}
		var decoded FilesState
		if err := DecodeSideState(wire, &decoded); err != nil {
			t.Fatal(err)
		}
		if decoded.ReadError != read || decoded.Error != state.Error {
			t.Fatalf("decoded state = %+v, want source %t and unchanged text", decoded, read)
		}
		var older struct {
			Folder string `json:"folder"`
			Error  string `json:"error"`
		}
		if err := json.Unmarshal(wire.State, &older); err != nil || older.Error != state.Error {
			t.Fatalf("older decoder = %+v, %v", older, err)
		}
	}
	wire := &SidePaneState{Kind: PaneFiles, State: json.RawMessage(`{"folder":"/src","error":"old server error"}`)}
	var decoded FilesState
	if err := DecodeSideState(wire, &decoded); err != nil || decoded.ReadError || decoded.Error != "old server error" {
		t.Fatalf("legacy state = %+v, %v", decoded, err)
	}
}
