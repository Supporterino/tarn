package sshexec

import "strings"

// QuoteCommand quotes argv for a remote POSIX shell and joins the words with one space. It is
// the only place argv becomes a command line (ADR 0006).
//
// A word made only of [A-Za-z0-9_@%+=:,./-] stays bare, an empty word becomes two single
// quotes, and any other word is wrapped in single quotes with each single quote written as
// quote, backslash, quote, quote (close, escape, reopen). An empty argv gives "".
//
// A POSIX shell cannot carry NUL bytes, so callers must reject them before calling.
//
// Replaces src/utils/zfs_ssh_exec_client.js buildCommand, which joined argv unescaped.
func QuoteCommand(argv []string) string {
	words := make([]string, len(argv))
	for i, w := range argv {
		words[i] = quoteWord(w)
	}
	return strings.Join(words, " ")
}

// quoteWord quotes one word as described for [QuoteCommand].
func quoteWord(w string) string {
	if w == "" {
		return "''"
	}
	if strings.IndexFunc(w, func(r rune) bool { return !isBare(r) }) < 0 {
		return w
	}
	return "'" + strings.ReplaceAll(w, "'", `'\''`) + "'"
}

// isBare reports whether r may appear unquoted in a word. Non-ASCII runes (and invalid UTF-8,
// which decodes to U+FFFD) are never bare.
func isBare(r rune) bool {
	switch {
	case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		return true
	}
	return strings.ContainsRune("_@%+=:,./-", r)
}
