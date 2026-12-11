package tmpl

import (
	"fmt"
	"sync"

	"github.com/Supporterino/tarn/internal/tmpl/raymond"
)

// Renderer renders Handlebars templates and caches each compiled template by its source text.
// The zero value is not usable; create one with [NewRenderer]. A Renderer is safe for
// concurrent use.
type Renderer struct {
	mu       sync.Mutex
	cache    map[string]*raymond.Template
	compiles int // parse attempts, for tests
}

// NewRenderer returns an empty Renderer.
func NewRenderer() *Renderer {
	return &Renderer{cache: make(map[string]*raymond.Template)}
}

// Render evaluates template against data and returns the result. Values written with {{ }}
// are HTML-escaped like Handlebars 4.7.8; {{{ }}} is not. A missing value renders as the empty
// string. Each distinct template is compiled once; templates that fail to parse are not cached.
func (r *Renderer) Render(template string, data any) (string, error) {
	tpl, err := r.compile(template)
	if err != nil {
		return "", err
	}
	out, err := tpl.Exec(data)
	if err != nil {
		return "", fmt.Errorf("render template %q: %w", template, err)
	}
	return out, nil
}

func (r *Renderer) compile(template string) (*raymond.Template, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if tpl, ok := r.cache[template]; ok {
		return tpl, nil
	}
	r.compiles++
	tpl, err := raymond.Parse(template)
	if err != nil {
		return nil, fmt.Errorf("parse template %q: %w", template, err)
	}
	r.cache[template] = tpl
	return tpl, nil
}
