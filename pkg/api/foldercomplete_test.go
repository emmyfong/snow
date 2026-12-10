package api

import (
	"bytes"
	"reflect"
	"testing"
)

func TestFolderCompleteRoundTrip(t *testing.T) {
	for _, message := range []Message{
		&FolderCompleteRequest{RequestID: "folder-1", Profile: "Ubuntu", Text: "/home/u/proj"},
		&FolderCompletion{RequestID: "folder-1", Text: "/home/u/proj", Matches: []string{"project-a", "project-b"}},
		&FolderCompletion{RequestID: "folder-2", Text: "/missing", Matches: []string{}, Err: "missing"},
	} {
		var buf bytes.Buffer
		if err := WriteFrame(&buf, message); err != nil {
			t.Fatal(err)
		}
		got, err := ReadFrame(&buf)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, message) {
			t.Fatalf("round trip = %#v, want %#v", got, message)
		}
	}
}

func TestFolderCompleteRequestValidation(t *testing.T) {
	for _, request := range []*FolderCompleteRequest{
		{},
		{RequestID: "folder-1"},
	} {
		if err := request.Validate(); err == nil {
			t.Fatalf("request %+v validated without an ID and folder text", request)
		}
	}
	if err := (&FolderCompleteRequest{RequestID: "folder-1", Text: "/work"}).Validate(); err != nil {
		t.Fatalf("valid request: %v", err)
	}
}
