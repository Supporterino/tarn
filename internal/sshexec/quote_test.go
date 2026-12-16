package sshexec

import (
	"fmt"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// scenario: Examples
func TestQuoteCommand(t *testing.T) {
	type tcase struct {
		name string
		argv []string
		want string
	}
	tests := []tcase{
		{"spec example", []string{"zfs", "set", "a=b c", "", "it's", "$HOME"}, `zfs set 'a=b c' '' 'it'\''s' '$HOME'`},
		{"empty argv", []string{}, ""},
		{"nil argv", nil, ""},
		{"empty word", []string{""}, "''"},
		{"bare punctuation", []string{"a_b@c%d+e=f:g,h.i/j-k"}, "a_b@c%d+e=f:g,h.i/j-k"},
		{"single quote alone", []string{"'"}, `''\'''`},
	}
	for _, c := range []string{" ", "\t", "\n", "~", "*", "?", "[", "#", "!", "&", ";", "|", "<", ">",
		"(", ")", "{", "}", "$", "`", `"`, `\`, "é"} {
		tests = append(tests, tcase{fmt.Sprintf("quotes %q", c), []string{"a" + c + "b"}, "'a" + c + "b'"})
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := QuoteCommand(tc.argv); got != tc.want {
				t.Errorf("QuoteCommand(%q) = %q, want %q", tc.argv, got, tc.want)
			}
		})
	}
}

func ExampleQuoteCommand() {
	fmt.Println(QuoteCommand([]string{"zfs", "set", "a=b c", "", "it's", "$HOME"}))
	// Output: zfs set 'a=b c' '' 'it'\''s' '$HOME'
}

func TestSplitWords(t *testing.T) {
	tests := []struct {
		in   string
		want []string
	}{
		{`a 'b c' "d\"e" f\ g ''`, []string{"a", "b c", `d"e`, "f g", ""}},
		{"&&", []string{"&&"}},
		{"", nil},
		{"  a \t b\n", []string{"a", "b"}},
		{"a\\\nb", []string{"ab"}},
		{`"a\qb"`, []string{`a\qb`}},
		{`a'b'"c"`, []string{"abc"}},
	}
	for _, tc := range tests {
		got, err := splitWords(tc.in)
		if err != nil {
			t.Errorf("splitWords(%q) error: %v", tc.in, err)
			continue
		}
		if diff := cmp.Diff(tc.want, got); diff != "" {
			t.Errorf("splitWords(%q) mismatch (-want +got):\n%s", tc.in, diff)
		}
	}
	for _, in := range []string{`'abc`, `"abc`, `abc\`} {
		if got, err := splitWords(in); err == nil {
			t.Errorf("splitWords(%q) = %q, want error", in, got)
		}
	}
}

// scenario: Round trip fuzz
func FuzzQuoteCommand(f *testing.F) {
	for _, s := range []string{
		"zfs\x00set\x00a=b c\x00\x00it's\x00$HOME",
		"",
		"'",
		"a\x00\x00b",
		"\n\t ",
		"$(rm -rf /)",
		"\\\"'",
		"\xff\xfe\x80",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		argv := strings.Split(s, "\x00")
		line := QuoteCommand(argv)
		got, err := splitWords(line)
		if err != nil {
			t.Fatalf("splitWords(QuoteCommand(%q) = %q): %v", argv, line, err)
		}
		if diff := cmp.Diff(argv, got); diff != "" {
			t.Errorf("round trip of %q via %q mismatch (-want +got):\n%s", argv, line, diff)
		}
	})
}
