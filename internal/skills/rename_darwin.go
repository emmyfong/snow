package skills

import "golang.org/x/sys/unix"

func renameNew(src, dst string) error { return unix.RenamexNp(src, dst, unix.RENAME_EXCL) }
