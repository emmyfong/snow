package api

import (
	"bytes"
	"reflect"
	"testing"
)

func TestEnvironmentMessageNumbers(t *testing.T) {
	if TypeEnvironmentListRequest != 53 || TypeEnvironmentList != 54 {
		t.Fatalf("numbers %d, %d", TypeEnvironmentListRequest, TypeEnvironmentList)
	}
}

func TestEnvironmentsRoundTrip(t *testing.T) {
	for _, m := range []Message{
		&EnvironmentListRequest{RequestID: "env", Folder: `\\wsl.localhost\Ubuntu\home\u`},
		&EnvironmentList{RequestID: "env", Options: []Environment{{Label: "This machine", Profile: "PowerShell"}, {Label: "WSL Ubuntu", Profile: "Ubuntu", Distro: "Ubuntu"}}, Selected: 1},
		&Attach{Session: "work", Create: true, Dir: "/home/u", Profile: "Ubuntu"},
	} {
		var buf bytes.Buffer
		if err := WriteFrame(&buf, m); err != nil {
			t.Fatal(err)
		}
		got, err := ReadFrame(&buf)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, m) {
			t.Fatalf("round trip = %#v, want %#v", got, m)
		}
	}
}
