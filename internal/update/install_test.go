package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
)

const (
	oldRelease = "v0.1.0"
	newRelease = "v0.2.0"
)

func TestUpdateReplacesBinary(t *testing.T) {
	target := testExecutable(t)
	archive := testArchive(t, binaryName)
	repo, requests := testRepository(t, newRelease, archive, sha256.Sum256(archive))
	tag, err := repo.install(t.Context(), oldRelease, target)
	if err != nil || tag != newRelease {
		t.Fatalf("install returned %q, %v", tag, err)
	}
	assertBinary(t, target, "new Snow")
	if got := requests.Load(); got != 3 {
		t.Fatalf("requests = %d, want metadata, checksum and archive", got)
	}

	tag, err = repo.install(t.Context(), tag, target)
	if err != nil || tag != newRelease {
		t.Fatalf("up-to-date install returned %q, %v", tag, err)
	}
	if got := requests.Load(); got != 4 {
		t.Fatalf("up-to-date checks made %d requests in total, want 4", got)
	}
}

func TestUpdateChecksumMismatch(t *testing.T) {
	target := testExecutable(t)
	repo, _ := testRepository(t, newRelease, testArchive(t, binaryName), sha256.Sum256([]byte("wrong")))
	_, err := repo.install(t.Context(), oldRelease, target)
	if err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("install error = %v, want checksum mismatch", err)
	}
	assertBinary(t, target, "old Snow")
}

func TestUpdateRefusesDevBuild(t *testing.T) {
	target := testExecutable(t)
	repo, requests := testRepository(t, newRelease, nil, [32]byte{})
	_, err := repo.install(t.Context(), "dev-123", target)
	if err == nil || !strings.Contains(err.Error(), "source build") {
		t.Fatalf("install error = %v, want source build guidance", err)
	}
	if requests.Load() != 0 {
		t.Fatal("the development build contacted the release server")
	}
	assertBinary(t, target, "old Snow")
}

func TestUpdateDoesNotDowngrade(t *testing.T) {
	target := testExecutable(t)
	repo, requests := testRepository(t, "v0.2.0", nil, [32]byte{})
	tag, err := repo.install(t.Context(), "v0.10.0", target)
	if err != nil || tag != "v0.10.0" || requests.Load() != 1 {
		t.Fatalf("downgrade check returned %q, %v, %d requests", tag, err, requests.Load())
	}
	assertBinary(t, target, "old Snow")
}

func TestUpdateArchiveMustContainBinaryAtRoot(t *testing.T) {
	target := testExecutable(t)
	archive := testArchive(t, "../"+binaryName)
	repo, _ := testRepository(t, newRelease, archive, sha256.Sum256(archive))
	if _, err := repo.install(t.Context(), oldRelease, target); err == nil {
		t.Fatal("installed an archive without the expected executable")
	}
	assertBinary(t, target, "old Snow")
}

func TestUpdateRejectsManagedInstall(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Caskroom", "snow")
	if runtime.GOOS == "windows" {
		dir = filepath.Join(t.TempDir(), "Microsoft", "WinGet", "Packages")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, binaryName)
	if err := os.WriteFile(target, []byte("old Snow"), 0o700); err != nil {
		t.Fatal(err)
	}
	repo, requests := testRepository(t, newRelease, nil, [32]byte{})
	if _, err := repo.install(t.Context(), oldRelease, target); err == nil || !strings.Contains(err.Error(), "managed externally") {
		t.Fatalf("install error = %v, want package manager guidance", err)
	}
	if requests.Load() != 0 {
		t.Fatal("a managed installation contacted the release server")
	}
	assertBinary(t, target, "old Snow")
}

func TestUpdateRejectsConcurrentInstall(t *testing.T) {
	target := testExecutable(t)
	lock, err := openLock(target + ".update.lock")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lock.Close() })
	repo, requests := testRepository(t, newRelease, nil, [32]byte{})
	_, err = repo.install(t.Context(), oldRelease, target)
	if err == nil || !strings.Contains(err.Error(), "another Snow update") || requests.Load() != 0 {
		t.Fatalf("concurrent install returned %v, made %d requests", err, requests.Load())
	}
	assertBinary(t, target, "old Snow")
}

func testExecutable(t *testing.T) string {
	t.Helper()
	// Use a canonical temp directory on macOS, where /var is a symlink.
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, binaryName)
	if err := os.WriteFile(target, []byte("old Snow"), 0o700); err != nil {
		t.Fatal(err)
	}
	return target
}

func assertBinary(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || string(got) != want {
		t.Fatalf("binary %q = %q, %v, want %q", path, got, err, want)
	}
}

func testRepository(t *testing.T, tag string, archive []byte, checksum [32]byte) (repository, *atomic.Int32) {
	t.Helper()
	name := "snow_" + runtime.GOOS + "_" + runtime.GOARCH + archiveExt
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		requests.Add(1)
		switch req.URL.Path {
		case "/latest":
			_, _ = fmt.Fprintf(w, `{"tag_name":%q}`, tag)
		case "/assets/" + tag + "/checksums.txt":
			_, _ = fmt.Fprintf(w, "%x  %s\n", checksum, name)
		case "/assets/" + tag + "/" + name:
			_, _ = w.Write(archive)
		default:
			http.NotFound(w, req)
		}
	}))
	t.Cleanup(server.Close)
	return repository{server.Client(), server.URL + "/latest", server.URL + "/assets/"}, &requests
}

func testArchive(t *testing.T, name string) []byte {
	t.Helper()
	content := []byte("new Snow")
	var out bytes.Buffer
	if archiveExt == ".zip" {
		writer := zip.NewWriter(&out)
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(content); err != nil {
			t.Fatal(err)
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		return out.Bytes()
	}
	compressed := gzip.NewWriter(&out)
	writer := tar.NewWriter(compressed)
	if err := writer.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(content))}); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := compressed.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestUpdateMissingAssetKeepsBinary(t *testing.T) {
	target := testExecutable(t)
	repo, _ := testRepository(t, newRelease, nil, [32]byte{})
	repo.assetsURL += "missing/"
	if _, err := repo.install(t.Context(), oldRelease, target); err == nil {
		t.Fatal("installed a missing release asset")
	}
	assertBinary(t, target, "old Snow")
}
