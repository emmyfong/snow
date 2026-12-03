package config

import (
	"fmt"
	"strings"

	"github.com/BurntSushi/toml"
)

func validateTables(md *toml.MetaData, data string) *Error {
	// BurntSushi/toml can discard a non-table value for a map field
	// without reporting a decode error.
	var raw map[string]any
	for _, key := range md.Keys() {
		if !tableSetting(key) {
			continue
		}
		kind := md.Type(key...)
		if kind == "Hash" {
			continue
		}
		// A quoted empty child key can share the parent's metadata
		// entry. Confirm the value before reporting a type error.
		if raw == nil {
			if _, err := toml.Decode(data, &raw); err != nil {
				return typeError(err)
			}
		}
		if isDecodedTable(raw, key) {
			continue
		}
		return &Error{Line: keyLine(data, key), Key: key.String(),
			Msg: fmt.Sprintf("expected a table, found %s", tableValueType(kind))}
	}
	return nil
}

func isDecodedTable(raw map[string]any, key toml.Key) bool {
	for _, part := range key {
		table, ok := raw[part].(map[string]any)
		if !ok {
			return false
		}
		raw = table
	}
	return true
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
