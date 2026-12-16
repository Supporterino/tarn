package command

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestPipelineValidate(t *testing.T) {
	from := func() Cmd {
		return Cmd{Name: "zfs", Args: []string{"send", "tank/a@s"}, Stdin: strings.NewReader("in")}
	}
	to := func() Cmd { return Cmd{Name: "zfs", Args: []string{"receive", "tank/b"}} }

	tests := []struct {
		name    string
		mutate  func(p *Pipeline)
		wantErr bool
	}{
		{"valid", func(*Pipeline) {}, false},
		{"scenario: To with stdin rejected", func(p *Pipeline) { p.To.Stdin = strings.NewReader("x") }, true},
		{"scenario: Dir rejected", func(p *Pipeline) { p.From.Dir = "/tmp" }, true},
		{"To.Dir rejected", func(p *Pipeline) { p.To.Dir = "/tmp" }, true},
		{"NUL in From.Name", func(p *Pipeline) { p.From.Name = "zf\x00s" }, true},
		{"NUL in To.Args", func(p *Pipeline) { p.To.Args[0] = "rec\x00eive" }, true},
		{"NUL in From.Env", func(p *Pipeline) { p.From.Env = []string{"A=b\x00c"} }, true},
		{"stage timeouts ignored", func(p *Pipeline) {
			p.From.Timeout = -1
			p.To.Timeout = time.Hour
		}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := Pipeline{From: from(), To: to()}
			tc.mutate(&p)
			err := p.Validate()
			if (err != nil) != tc.wantErr {
				t.Fatalf("Validate() = %v, want error %t", err, tc.wantErr)
			}
			var exitErr *ExitError
			if errors.As(err, &exitErr) {
				t.Errorf("Validate() = %v, want a plain error, not *ExitError", err)
			}
		})
	}
}
