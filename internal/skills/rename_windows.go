package skills

import "os"

func renameNew(src, dst string) error { return os.Rename(src, dst) }
