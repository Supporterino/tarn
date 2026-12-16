package zfs

import (
	"strconv"
	"strings"
)

// Value is a property value as zfs prints it; "-" and "" mean unset.
type Value string

// IsSet reports whether v is neither "" nor "-". Ported from src/utils/zfs.js isPropertyValueSet.
func (v Value) IsSet() bool { return v != "" && v != "-" }

// Int64 parses v as a base-10 integer; ok is false when v is unset or not an integer.
func (v Value) Int64() (n int64, ok bool) {
	if !v.IsSet() {
		return 0, false
	}
	n, err := strconv.ParseInt(string(v), 10, 64)
	return n, err == nil
}

// Bool parses true/on/yes and false/off/no, case-insensitively; ok is false for anything else.
func (v Value) Bool() (b, ok bool) {
	switch strings.ToLower(string(v)) {
	case "true", "on", "yes":
		return true, true
	case "false", "off", "no":
		return false, true
	}
	return false, false
}

// IsPropertyValueSet reports whether s is a set property value, as [Value.IsSet].
func IsPropertyValueSet(s string) bool { return Value(s).IsSet() }
