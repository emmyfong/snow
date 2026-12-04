package update

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
)

var stableTag = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

// parseVersion accepts the stable tags used for published Snow binaries.
// Local builds and prereleases keep their own install source.
func parseVersion(v string) ([3]uint64, bool) {
	var numbers [3]uint64
	match := stableTag.FindStringSubmatch(v)
	if match == nil {
		return numbers, false
	}
	for i, part := range match[1:] {
		n, err := strconv.ParseUint(part, 10, 64)
		if err != nil {
			return numbers, false
		}
		numbers[i] = n
	}
	return numbers, true
}

func newer(candidate, installed string) bool {
	want, ok := parseVersion(candidate)
	have, valid := parseVersion(installed)
	return ok && valid && slices.CompareFunc(want[:], have[:], cmp.Compare) > 0
}
