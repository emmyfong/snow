package config

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// Error reports a config file that Snow cannot use. Callers can show it to
// the user as is: the message names the file, the line, and the key.
type Error struct {
	Path string // the config file
	Line int    // the line of the problem, from 1; 0 when unknown
	Key  string // the dotted TOML key, such as "scrollback.lines"; "" when unknown
	Msg  string // what is wrong
	Err  error  // the underlying cause, such as a read or TOML error; may be nil
}

// Error returns the message, for example
// `~/.snow/config.toml: line 3: key "keys.prefx": unknown key`.
func (e *Error) Error() string {
	var b strings.Builder
	b.WriteString(e.Path)
	if e.Line > 0 {
		fmt.Fprintf(&b, ": line %d", e.Line)
	}
	if e.Key != "" {
		fmt.Fprintf(&b, ": key %q", e.Key)
	}
	b.WriteString(": ")
	b.WriteString(e.Msg)
	return b.String()
}

// Unwrap returns the underlying cause, so errors.Is and errors.As see it.
func (e *Error) Unwrap() error { return e.Err }

// Locate returns an *Error for a setting that a later stage rejected, for
// example a key binding that names no action. It finds the setting's line in
// the file at path; key is the setting's path in the file, such as
// {"keys", "bind", "%"}. Locate never fails: if the file cannot be read, the
// error has no line.
func Locate(path string, key []string, msg string, cause error) *Error {
	e := &Error{Path: path, Msg: msg, Err: cause}
	parts := make([]string, len(key))
	for i, k := range key {
		parts[i] = quoteKey(k)
	}
	e.Key = strings.Join(parts, ".")
	if data, err := os.ReadFile(path); err == nil {
		e.Line = keyLine(string(data), key)
	}
	return e
}

// BurntSushi/toml v1.6.0 reports type mismatches as plain errors with a
// Go-quoted key and, when available, a line number.
var typeErrorText = regexp.MustCompile(`^toml: (?:line (\d+) )?\(last key ("(?:[^"\\]|\\.)*")\): (.*)$`)

// typeError turns a TOML decode error that is not a ParseError into an
// *Error with the line and the key its text names.
func typeError(err error) *Error {
	result := &Error{Msg: err.Error(), Err: err}
	m := typeErrorText.FindStringSubmatch(result.Msg)
	if m == nil {
		return result
	}
	key, keyErr := strconv.Unquote(m[2])
	if keyErr != nil {
		return result
	}
	if m[1] != "" {
		line, lineErr := strconv.Atoi(m[1])
		if lineErr != nil {
			return result
		}
		result.Line = line
	}
	result.Key = key
	result.Msg = describeTypeMismatch(m[3])
	return result
}

func describeTypeMismatch(msg string) string {
	var actual, expected string
	if detail, ok := strings.CutPrefix(msg, "incompatible types: TOML value has type "); ok {
		actual, expected, _ = strings.Cut(detail, "; destination has type ")
	} else if strings.HasPrefix(msg, "type mismatch for ") {
		_, actual, _ = strings.Cut(msg, ": expected table but found ")
		expected = "table"
	}
	actualName := typeName(actual)
	expectedName := typeName(expected)
	if actualName == "" || expectedName == "" {
		// Keep the decoder's detail if it uses a format or type name we do not recognize.
		return msg
	}
	return fmt.Sprintf("expected %s, found %s", expectedName, actualName)
}

func typeName(name string) string {
	switch name {
	case "string":
		return "text"
	case "int64":
		return "a number"
	case "integer":
		return "a whole number"
	case "float64", "float":
		return "a decimal number"
	case "bool", "boolean":
		return "a true or false value"
	case "time.Time":
		return "a date or time"
	case "[]any", "slice":
		return "a list"
	case "map[string]any", "table", "map":
		return "a table"
	case "[]map[string]any":
		return "a list of tables"
	default:
		return ""
	}
}
