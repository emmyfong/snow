package update

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	maxArchive = 128 << 20
	maxBinary  = 256 << 20
)

func (r repository) stage(ctx context.Context, tag, name, dir string, mode fs.FileMode) error {
	base := r.assetsURL + tag + "/"
	var want []byte
	if err := r.read(ctx, base+"checksums.txt", "text/plain", func(body io.Reader) error {
		scan := bufio.NewScanner(io.LimitReader(body, 1<<20))
		for scan.Scan() {
			fields := strings.Fields(scan.Text())
			if len(fields) == 2 && fields[1] == name {
				digest, err := hex.DecodeString(fields[0])
				if err != nil || len(digest) != sha256.Size {
					return fmt.Errorf("invalid checksum for %s", name)
				}
				want = digest
				return nil
			}
		}
		if err := scan.Err(); err != nil {
			return err
		}
		return fmt.Errorf("checksums.txt has no entry for %s", name)
	}); err != nil {
		return fmt.Errorf("read release checksum: %w", err)
	}
	path := filepath.Join(dir, name)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("stage archive: %w", err)
	}
	hash := sha256.New()
	downloadErr := r.read(ctx, base+name, "application/octet-stream", func(body io.Reader) error {
		size, err := io.Copy(io.MultiWriter(f, hash), io.LimitReader(body, maxArchive+1))
		if err == nil && size > maxArchive {
			return fmt.Errorf("release archive exceeds download limit")
		}
		return err
	})
	if err := errors.Join(downloadErr, f.Close()); err != nil {
		return fmt.Errorf("download %s: %w", name, err)
	}
	if !bytes.Equal(hash.Sum(nil), want) {
		return fmt.Errorf("checksum mismatch for %s", name)
	}
	dest := filepath.Join(dir, binaryName)
	if archiveExt == ".zip" {
		return extractZip(path, dest, mode)
	}
	return extractTar(path, dest, mode)
}

func extractZip(path, dest string, mode fs.FileMode) (err error) {
	reader, err := zip.OpenReader(path)
	if err != nil {
		return fmt.Errorf("open zip release: %w", err)
	}
	defer func() { err = errors.Join(err, reader.Close()) }()
	for _, entry := range reader.File {
		if entry.Name != binaryName {
			continue
		}
		if !entry.Mode().IsRegular() || entry.UncompressedSize64 > maxBinary {
			return fmt.Errorf("invalid executable entry in release")
		}
		file, err := entry.Open()
		if err != nil {
			return fmt.Errorf("open release executable: %w", err)
		}
		return errors.Join(writeExecutable(dest, mode, file), file.Close())
	}
	return fmt.Errorf("release archive has no %s", binaryName)
}

func extractTar(path, dest string, mode fs.FileMode) (err error) {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open tar release: %w", err)
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	decompress, err := gzip.NewReader(file)
	if err != nil {
		return fmt.Errorf("open compressed release: %w", err)
	}
	defer func() { err = errors.Join(err, decompress.Close()) }()
	reader := tar.NewReader(io.LimitReader(decompress, maxBinary+maxArchive))
	for {
		entry, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return fmt.Errorf("release archive has no %s", binaryName)
		}
		if err != nil {
			return fmt.Errorf("read release archive: %w", err)
		}
		if entry.Name != binaryName {
			continue
		}
		if entry.Typeflag != tar.TypeReg || entry.Size > maxBinary {
			return fmt.Errorf("invalid executable entry in release")
		}
		return writeExecutable(dest, mode, reader)
	}
}

func writeExecutable(dest string, mode fs.FileMode, body io.Reader) error {
	file, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("stage executable: %w", err)
	}
	size, err := io.Copy(file, io.LimitReader(body, maxBinary+1))
	if err == nil && (size == 0 || size > maxBinary) {
		err = fmt.Errorf("invalid executable size %d", size)
	}
	if err == nil {
		err = file.Chmod(mode)
	}
	if err == nil {
		err = file.Sync()
	}
	if err := errors.Join(err, file.Close()); err != nil {
		return fmt.Errorf("write the staged executable: %w", err)
	}
	return nil
}
