package mounter

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

const redactKey = "password="

// redactPasswords replaces every password= value in s with "redacted". It is a hand-written port
// of the JavaScript regular expression (?<=password=)(?:(["'])(?:\\\1|.)*?\1|[^,\s]+) with the
// flags gi, because RE2 has neither look-behind nor back-references. A quoted value runs to its
// closing quote (backslash-escaped quotes do not close it); otherwise the value runs to the next
// comma or white space.
//
// shortcut: whitespace is unicode.IsSpace plus U+FEFF, which equals JavaScript \s; the "i" flag
// is folded for ASCII only. Upgrade if a password option ever carries non-ASCII keys.
//
// Ported from src/utils/mount.js exec (https://regex101.com/r/FHIbcw/3).
func redactPasswords(s string) string {
	var b strings.Builder
	last := 0 // s[:last] has been written
	for p := len(redactKey); p < len(s); {
		if !strings.EqualFold(s[p-len(redactKey):p], redactKey) {
			p++
			continue
		}
		end := passwordValueEnd(s, p)
		if end == p {
			p++
			continue
		}
		b.WriteString(s[last:p])
		b.WriteString("redacted")
		last, p = end, end
	}
	if last == 0 {
		return s
	}
	b.WriteString(s[last:])
	return b.String()
}

// passwordValueEnd returns the end offset of the value starting at i, or i when there is none.
func passwordValueEnd(s string, i int) int {
	if i >= len(s) {
		return i
	}
	if q := s[i]; q == '"' || q == '\'' {
		if end, ok := quotedEnd(s, i, q); ok {
			return end
		}
	}
	j := i
	for j < len(s) {
		r, n := utf8.DecodeRuneInString(s[j:])
		if r == ',' || unicode.IsSpace(r) || r == '\ufeff' {
			break
		}
		j += n
	}
	return j
}

// quotedEnd matches (?:\\q|.)*?q after the opening quote at s[i], lazily. On failure the regex
// backtracks to the last escaped quote and closes there.
func quotedEnd(s string, i int, q byte) (end int, ok bool) {
	lastEsc := -1
	for j := i + 1; j < len(s); {
		switch c := s[j]; {
		case c == q:
			return j + 1, true
		case c == '\\' && j+1 < len(s) && s[j+1] == q:
			lastEsc = j + 1
			j += 2
		case c == '\n' || c == '\r' || strings.HasPrefix(s[j:], "\u2028") || strings.HasPrefix(s[j:], "\u2029"):
			j = len(s) // JavaScript "." does not match line terminators
		default:
			j++
		}
	}
	if lastEsc >= 0 {
		return lastEsc + 1, true
	}
	return 0, false
}
