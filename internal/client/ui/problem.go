package ui

import "strings"

// Problem joins a problem title and its cause without repeating a leading
// phrase from the cause.
func Problem(problem string, err error) string {
	if err == nil || err.Error() == "" {
		return problem
	}
	text := err.Error()
	if problem == "" {
		first, rest, ok := strings.Cut(text, ": ")
		prefix := first + ": "
		if ok && len(rest) >= len(prefix) && strings.EqualFold(rest[:len(prefix)], prefix) {
			text = first + ": " + rest[len(prefix):]
		}
	} else {
		prefix := problem + ": "
		for len(text) >= len(prefix) && strings.EqualFold(text[:len(prefix)], prefix) {
			text = text[len(prefix):]
		}
		return problem + ": " + text
	}
	return text
}
