package server

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/emmyfong/snow/internal/apitest"
	"github.com/emmyfong/snow/internal/files"
	"github.com/emmyfong/snow/internal/shell"
	"github.com/emmyfong/snow/pkg/api"
)

func TestFolderCompleteMatches(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"alpha", "alpine", "Alto", ".hidden", "hollow"} {
		if err := os.Mkdir(filepath.Join(root, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "almanac"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Symlink(filepath.Join(root, "alpha"), filepath.Join(root, "al-link")); err != nil {
			t.Fatalf("create directory symlink: %v", err)
		}
	}
	for i := range 55 {
		if err := os.Mkdir(filepath.Join(root, fmt.Sprintf("match-%02d", i)), 0o700); err != nil {
			t.Fatal(err)
		}
	}

	s := newTestServer(t)
	c := connect(t, s, 80, 24)
	profile := shellProfile()
	for _, tt := range []struct {
		name    string
		text    string
		want    []string
		wantErr bool
	}{
		{name: "one match", text: filepath.Join(root, "alph"), want: []string{"alpha"}},
		{name: "several matches sorted", text: filepath.Join(root, "al"), want: expectedFolderMatches(runtime.GOOS == "windows" || runtime.GOOS == "darwin")},
		{name: "hidden only when requested", text: filepath.Join(root, ".h"), want: []string{".hidden"}},
		{name: "regular prefix excludes hidden", text: filepath.Join(root, "h"), want: []string{"hollow"}},
		{name: "files are excluded", text: filepath.Join(root, "alman"), want: []string{}},
		{name: "directory symlinks are excluded", text: filepath.Join(root, "al-l"), want: []string{}},
		{name: "no match", text: filepath.Join(root, "zz"), want: []string{}},
		{name: "missing parent", text: filepath.Join(root, "missing", "x"), wantErr: true},
		{name: "cap at 50", text: filepath.Join(root, "match-"), want: numberedFolders(50)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			requestID := "folder-" + tt.name
			c.Send(&api.FolderCompleteRequest{RequestID: requestID, Profile: profile, Text: tt.text})
			got, problem := apitest.Reply[*api.FolderCompletion](c)
			if problem != nil {
				t.Fatalf("folder completion reply: %+v", problem)
			}
			if got.RequestID != requestID || got.Text != tt.text || !slices.Equal(got.Matches, tt.want) || (got.Err != "") != tt.wantErr {
				t.Fatalf("folder completion %+v, want matches %q, error=%v", got, tt.want, tt.wantErr)
			}
		})
	}
}

func TestFolderCompleteWSLPath(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("WSL UNC paths are available only to the native Windows server")
	}
	var distro string
	for _, profile := range shell.Detect() {
		if profile.Kind == shell.KindWSL {
			distro = profile.Distro
			break
		}
	}
	if distro == "" {
		t.Skip("no WSL distribution is installed")
	}
	root, err := os.MkdirTemp(files.OSPath("/tmp", distro), "snow-folder-complete-")
	if err != nil {
		t.Fatalf("create folder in WSL distribution %q: %v", distro, err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(root); err != nil {
			t.Errorf("remove WSL folder %q: %v", root, err)
		}
	})
	if err := os.Mkdir(filepath.Join(root, "Folder"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "file"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	_, linuxRoot, ok := shell.UNCToWSL(root)
	if !ok {
		t.Fatalf("temporary WSL path %q did not parse", root)
	}

	s := newTestServer(t)
	s.launch = environmentServer(distro).launch
	c := connect(t, s, 80, 24)
	text := path.Join(linuxRoot, "Fol")
	c.Send(&api.FolderCompleteRequest{RequestID: "wsl-folder", Profile: distro, Text: text})
	got, problem := apitest.Reply[*api.FolderCompletion](c)
	if problem != nil || got.RequestID != "wsl-folder" || got.Text != text || !slices.Equal(got.Matches, []string{"Folder"}) || got.Err != "" {
		t.Fatalf("WSL folder completion %+v, problem %+v", got, problem)
	}
	text = path.Join(linuxRoot, "fol")
	c.Send(&api.FolderCompleteRequest{RequestID: "wsl-case", Profile: distro, Text: text})
	got, problem = apitest.Reply[*api.FolderCompletion](c)
	if problem != nil || got.RequestID != "wsl-case" || got.Text != text || len(got.Matches) != 0 || got.Err != "" {
		t.Fatalf("WSL case-sensitive folder completion %+v, problem %+v", got, problem)
	}
}

func TestFolderCompleteSlowReadDoesNotBlockRequests(t *testing.T) {
	s := newTestServer(t)
	entered, release := make(chan struct{}), make(chan struct{})
	s.folderReader = func(string) ([]os.DirEntry, error) {
		close(entered)
		<-release
		return []os.DirEntry{}, nil
	}
	t.Cleanup(func() { close(release) })
	c := connect(t, s, 80, 24)
	c.Send(&api.FolderCompleteRequest{RequestID: "slow-folder", Profile: shellProfile(), Text: filepath.Join(t.TempDir(), "fol")})
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("folder reader did not start")
	}
	c.Send(&api.EnvironmentListRequest{RequestID: "after-folder"})
	if list, problem := apitest.Reply[*api.EnvironmentList](c); problem != nil || list.RequestID != "after-folder" {
		t.Fatalf("request behind folder read: reply %+v, problem %+v", list, problem)
	}
	completion, problem := apitest.Reply[*api.FolderCompletion](c)
	if problem != nil || completion.RequestID != "slow-folder" || completion.Err != "folder lookup timed out" {
		t.Fatalf("slow folder completion %+v, problem %+v", completion, problem)
	}
}

func expectedFolderMatches(caseInsensitive bool) []string {
	if !caseInsensitive {
		return []string{"alpha", "alpine"}
	}
	return []string{"Alto", "alpha", "alpine"}
}

func numberedFolders(count int) []string {
	got := make([]string, count)
	for i := range count {
		got[i] = fmt.Sprintf("match-%02d", i)
	}
	return got
}
