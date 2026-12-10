// Package pathmatch shares platform-aware prefix rules for folder completion.
package pathmatch

import "unicode"

// HasPrefix reports whether name starts with prefix, following the selected
// environment's filesystem case rules.
func HasPrefix(name, prefix, distro string) bool {
	nameRunes, prefixRunes := []rune(name), []rune(prefix)
	if len(prefixRunes) > len(nameRunes) {
		return false
	}
	sensitive := caseSensitive(distro)
	for i, r := range prefixRunes {
		candidate := nameRunes[i]
		if !sensitive {
			r, candidate = unicode.ToLower(r), unicode.ToLower(candidate)
		}
		if candidate != r {
			return false
		}
	}
	return true
}

// CommonPrefix returns the longest prefix shared by names. When matching is
// case-insensitive, it keeps the spelling of the first name.
func CommonPrefix(names []string, distro string) string {
	if len(names) == 0 {
		return ""
	}
	common := []rune(names[0])
	limit := len(common)
	sensitive := caseSensitive(distro)
	for _, name := range names[1:] {
		candidate := []rune(name)
		i := 0
		for i < limit && i < len(candidate) {
			a, b := common[i], candidate[i]
			if !sensitive {
				a, b = unicode.ToLower(a), unicode.ToLower(b)
			}
			if a != b {
				break
			}
			i++
		}
		limit = i
	}
	return string(common[:limit])
}
