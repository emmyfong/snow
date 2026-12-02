package config

import (
	"fmt"
	"strings"

	"github.com/BurntSushi/toml"
)

func validateTables(md *toml.MetaData, data string) *Error {
	// BurntSushi/toml can discard a non-table value for a map field
	// without reporting a decode error.
	for _, key := range md.Keys() {
		if !tableSetting(key) {
			continue
		}
		kind := md.Type(key...)
		if kind != "Hash" {
			return &Error{Line: keyLine(data, key), Key: key.String(),
				Msg: fmt.Sprintf("expected a table, found %s", tableValueType(kind))}
		}
	}
	return nil
}

func tableSetting(key toml.Key) bool {
	switch len(key) {
	case 1:
		switch strings.ToLower(key[0]) {
		case "provider", "agent", "role":
			return true
		}
	case 2:
		return strings.EqualFold(key[0], "keys") && strings.EqualFold(key[1], "bind")
	case 3:
		return strings.EqualFold(key[0], "agent") && strings.EqualFold(key[2], "env")
	}
	return false
}

func tableValueType(kind string) string {
	switch kind {
	case "Integer":
		return typeName("int64")
	case "Datetime":
		return typeName("time.Time")
	case "Array":
		return typeName("slice")
	case "ArrayHash":
		return typeName("[]map[string]any")
	}
	if name := typeName(strings.ToLower(kind)); name != "" {
		return name
	}
	return kind
}
