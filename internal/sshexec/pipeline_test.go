package sshexec

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/Supporterino/tarn/internal/command"
)

func sendReceive() command.Pipeline {
	return command.Pipeline{
		From: command.Cmd{Name: "zfs", Args: []string{"send", "tank/a@s"}, Sudo: true},
		To:   command.Cmd{Name: "zfs", Args: []string{"receive", "tank/b c"}, Sudo: true},
	}
}

func okPipeline(string) (uint32, string, string) { return 0, "", "" }

func TestRunPipelineLine(t *testing.T) { // scenario: Line sent to the server
	srv := newTestServer(t, withPipeline(okPipeline))
	c := newClient(t, srv.options(), Deps{})
	if _, err := c.RunPipeline(t.Context(), sendReceive()); err != nil {
		t.Fatalf("RunPipeline() = %v", err)
	}
	want := []string{"sudo -n zfs send tank/a@s | sudo -n zfs receive 'tank/b c'"}
	if diff := cmp.Diff(want, srv.Lines()); diff != "" {
		t.Errorf("server lines (-want +got):\n%s", diff)
	}
}

func TestRunPipelineEnvPerStage(t *testing.T) {
	srv := newTestServer(t, withPipeline(okPipeline))
	c := newClient(t, srv.options(), Deps{})
	p := command.Pipeline{
		From: command.Cmd{Name: "zfs", Args: []string{"send", "a@s"}, Env: []string{"LANG=C"}},
		To:   command.Cmd{Name: "zfs", Args: []string{"receive", "b"}},
	}
	if _, err := c.RunPipeline(t.Context(), p); err != nil {
		t.Fatalf("RunPipeline() = %v", err)
	}
	want := []string{"env LANG=C zfs send a@s | zfs receive b"}
	if diff := cmp.Diff(want, srv.Lines()); diff != "" {
		t.Errorf("server lines (-want +got):\n%s", diff)
	}
}

func TestRunPipelineStdout(t *testing.T) {
	srv := newTestServer(t, withPipeline(func(string) (uint32, string, string) { return 0, "ok\n", "" }))
	c := newClient(t, srv.options(), Deps{})
	res, err := c.RunPipeline(t.Context(), sendReceive())
	if err != nil {
		t.Fatalf("RunPipeline() = %v", err)
	}
	if got := string(res.Stdout); got != "ok\n" {
		t.Errorf("RunPipeline() stdout = %q, want %q", got, "ok\n")
	}
}

func TestRunPipelineNonZero(t *testing.T) { // scenario: Non-zero status
	const stderr = "cannot receive new filesystem stream: destination 'tank/b' exists\n"
	srv := newTestServer(t, withPipeline(func(string) (uint32, string, string) { return 1, "", stderr }))
	c := newClient(t, srv.options(), Deps{})
	res, err := c.RunPipeline(t.Context(), sendReceive())
	var ee *command.ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("RunPipeline() error = %v, want an *command.ExitError", err)
	}
	if ee.Result.ExitCode != 1 || res.ExitCode != 1 {
		t.Errorf("RunPipeline() exit code = %d (error %d), want 1", res.ExitCode, ee.Result.ExitCode)
	}
	if !strings.Contains(string(ee.Result.Stderr), stderr) {
		t.Errorf("RunPipeline() stderr = %q, want it to contain %q", ee.Result.Stderr, stderr)
	}
}

func TestRunPipelineInvalidOpensNoSession(t *testing.T) { // scenario: Invalid pipeline opens no session
	srv := newTestServer(t, withPipeline(okPipeline))
	c := newClient(t, srv.options(), Deps{})
	tests := map[string]func(*command.Pipeline){
		"to dir":    func(p *command.Pipeline) { p.To.Dir = "/x" },
		"to stdin":  func(p *command.Pipeline) { p.To.Stdin = strings.NewReader("x") },
		"bad env":   func(p *command.Pipeline) { p.From.Env = []string{"1BAD=x"} },
		"to NUL":    func(p *command.Pipeline) { p.To.Name = "zf\x00s" },
		"from args": func(p *command.Pipeline) { p.From.Args = []string{"a\x00"} },
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			p := sendReceive()
			mutate(&p)
			res, err := c.RunPipeline(t.Context(), p)
			var ee *command.ExitError
			if err == nil || errors.As(err, &ee) {
				t.Errorf("RunPipeline() error = %v, want a plain error", err)
			}
			if res.ExitCode != -1 {
				t.Errorf("RunPipeline() exit code = %d, want -1", res.ExitCode)
			}
		})
	}
	if n, lines := srv.execs.Load(), srv.Lines(); n != 0 || len(lines) != 0 || srv.accepted.Load() != 0 {
		t.Errorf("server saw %d execs %q and %d connections, want none", n, lines, srv.accepted.Load())
	}
}
