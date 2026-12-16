package sshexec

import (
	"errors"
	"strings"
)

// splitWords splits s into words like a POSIX shell's tokenizer, without any expansion or
// operators: unquoted blanks (space, tab, newline) separate words; '...' is literal; "..." is
// literal except that backslash escapes $, `, ", \ and newline (backslash-newline is removed); an
// unquoted backslash escapes the next character (backslash-newline removed). A word started by
// quotes exists even if empty (a pair of single quotes gives ""). Unterminated quotes or a trailing backslash return an
// error. It works on bytes, so invalid UTF-8 passes through unchanged.
func splitWords(s string) ([]string, error) {
	var (
		words   []string
		cur     strings.Builder
		started bool
	)
	flush := func() {
		if started {
			words = append(words, cur.String())
			cur.Reset()
			started = false
		}
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case ' ', '\t', '\n':
			flush()
		case '\\':
			if i+1 >= len(s) {
				return nil, errors.New("trailing backslash")
			}
			i++
			if s[i] != '\n' {
				cur.WriteByte(s[i])
				started = true
			}
		case '\'':
			end := strings.IndexByte(s[i+1:], '\'')
			if end < 0 {
				return nil, errors.New("unterminated single quote")
			}
			cur.WriteString(s[i+1 : i+1+end])
			started = true
			i += end + 1
		case '"':
			started = true
			closed := false
			for i++; i < len(s); i++ {
				if s[i] == '"' {
					closed = true
					break
				}
				if s[i] == '\\' && i+1 < len(s) && strings.IndexByte("$`\"\\\n", s[i+1]) >= 0 {
					i++
					if s[i] == '\n' {
						continue
					}
				}
				cur.WriteByte(s[i])
			}
			if !closed {
				return nil, errors.New("unterminated double quote")
			}
		default:
			cur.WriteByte(c)
			started = true
		}
	}
	flush()
	return words, nil
}
