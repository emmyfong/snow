package skills

import "golang.org/x/sys/unix"

// renameNew never replaces an entry that appeared during the copy.
func renameNew(src, dst string) error {
	return unix.Renameat2(unix.AT_FDCWD, src, unix.AT_FDCWD, dst, unix.RENAME_NOREPLACE)
}
