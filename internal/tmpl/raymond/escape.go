package raymond

import (
	"strings"
)

//
// Escaping follows Handlebars 4.7.8 `escapeExpression` (lib/handlebars/utils.js), which maps
//    & < > " ' ` =
// to
//    &amp; &lt; &gt; &quot; &#x27; &#x60; &#x3D;
//
// Upstream raymond (derived from Go's html/escape.go) wrote &apos; for ' and left ` and =
// alone; Tarn patches it to the table above (ADR 0008).
//

type writer interface {
	WriteString(string) (int, error)
}

const escapedChars = "&'<>\"`="

func escape(w writer, s string) error {
	i := strings.IndexAny(s, escapedChars)
	for i != -1 {
		if _, err := w.WriteString(s[:i]); err != nil {
			return err
		}
		var esc string
		switch s[i] {
		case '&':
			esc = "&amp;"
		case '\'':
			esc = "&#x27;"
		case '<':
			esc = "&lt;"
		case '>':
			esc = "&gt;"
		case '"':
			esc = "&quot;"
		case '`':
			esc = "&#x60;"
		case '=':
			esc = "&#x3D;"
		default:
			panic("unrecognized escape character")
		}
		s = s[i+1:]
		if _, err := w.WriteString(esc); err != nil {
			return err
		}
		i = strings.IndexAny(s, escapedChars)
	}
	_, err := w.WriteString(s)
	return err
}

// Escape escapes special HTML characters.
//
// It can be used by helpers that return a SafeString and that need to escape some content by themselves.
func Escape(s string) string {
	if strings.IndexAny(s, escapedChars) == -1 {
		return s
	}
	var sb strings.Builder
	_ = escape(&sb, s) // strings.Builder never fails
	return sb.String()
}
