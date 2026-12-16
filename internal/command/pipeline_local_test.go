package command

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func sleepCmd() Cmd { return Cmd{Name: "sleep", Args: []string{"30"}} }

// scenario: Data flows through
func TestLocalRunPipeline_dataFlows(t *testing.T) {
	localSkipWindows(t)
	p := Pipeline{
		From: Cmd{Name: "printf", Args: []string{`a\nb\n`}},
		To:   Cmd{Name: "cat"},
	}
	res, err := Local{}.RunPipeline(context.Background(), p)
	if err != nil {
		t.Fatalf("RunPipeline(printf | cat) error = %v, want nil", err)
	}
	if got, want := string(res.Stdout), "a\nb\n"; got != want {
		t.Errorf("RunPipeline(printf | cat) Stdout = %q, want %q", got, want)
	}
}

// scenario: From fails
func TestLocalRunPipeline_fromFails(t *testing.T) {
	localSkipWindows(t)
	p := Pipeline{
		From: Cmd{Name: "cat", Args: []string{"/tarn-no-such-file"}},
		To:   Cmd{Name: "cat"},
	}
	res, err := Local{}.RunPipeline(context.Background(), p)
	var ee *ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("RunPipeline(cat missing | cat) error = %v, want *ExitError", err)
	}
	if res.ExitCode != 1 {
		t.Errorf("RunPipeline(cat missing | cat) ExitCode = %d, want 1", res.ExitCode)
	}
	if !strings.Contains(string(res.Stderr), "/tarn-no-such-file") {
		t.Errorf("RunPipeline(cat missing | cat) Stderr = %q, want it to mention /tarn-no-such-file", res.Stderr)
	}
}

// scenario: To fails
func TestLocalRunPipeline_toFails(t *testing.T) {
	localSkipWindows(t)
	p := Pipeline{From: Cmd{Name: "printf", Args: []string{"x"}}, To: Cmd{Name: "false"}}
	res, err := Local{}.RunPipeline(context.Background(), p)
	var ee *ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("RunPipeline(printf | false) error = %v, want *ExitError", err)
	}
	if res.ExitCode != 1 {
		t.Errorf("RunPipeline(printf | false) ExitCode = %d, want 1", res.ExitCode)
	}
}

// scenario: Data flows through (stderr order and per-stage env)
func TestLocalRunPipeline_stderrOrder(t *testing.T) {
	localSkipWindows(t)
	p := Pipeline{
		From: Cmd{Name: "cat", Args: []string{"/tarn-no-such-file"}},
		To:   Cmd{Name: "cat", Args: []string{"/tarn-other-missing"}},
	}
	res, err := Local{}.RunPipeline(context.Background(), p)
	var ee *ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("RunPipeline(cat a | cat b) error = %v, want *ExitError", err)
	}
	stderr := string(res.Stderr)
	i, j := strings.Index(stderr, "/tarn-no-such-file"), strings.Index(stderr, "/tarn-other-missing")
	if i < 0 || j < 0 || i > j {
		t.Errorf("RunPipeline Stderr = %q, want From's message before To's", stderr)
	}
	if res.ExitCode != 1 {
		t.Errorf("RunPipeline ExitCode = %d, want 1", res.ExitCode)
	}
}

func TestLocalRunPipeline_stageEnv(t *testing.T) {
	localSkipWindows(t)
	p := Pipeline{
		From: Cmd{Name: "printenv", Args: []string{"TARN_P"}, Env: []string{"TARN_P=x"}},
		To:   Cmd{Name: "cat"},
	}
	res, err := Local{}.RunPipeline(context.Background(), p)
	if err != nil {
		t.Fatalf("RunPipeline(printenv | cat) error = %v, want nil", err)
	}
	if got, want := string(res.Stdout), "x\n"; got != want {
		t.Errorf("RunPipeline(printenv | cat) Stdout = %q, want %q", got, want)
	}
}

func TestLocalRunPipeline_fromStdin(t *testing.T) {
	localSkipWindows(t)
	p := Pipeline{From: Cmd{Name: "cat", Stdin: bytes.NewReader([]byte("in"))}, To: Cmd{Name: "cat"}}
	res, err := Local{}.RunPipeline(context.Background(), p)
	if err != nil || string(res.Stdout) != "in" {
		t.Errorf("RunPipeline(cat < in | cat) = %q, %v, want %q, nil", res.Stdout, err, "in")
	}
}

// scenario: Timeout kills both stages
func TestLocalRunPipeline_timeout(t *testing.T) {
	localSkipWindows(t)
	tests := []struct {
		name  string
		local Local
		pipe  Pipeline
	}{
		{"pipeline timeout", Local{}, Pipeline{From: sleepCmd(), To: Cmd{Name: "cat"}, Timeout: 100 * time.Millisecond}},
		{"default timeout", Local{DefaultTimeout: 100 * time.Millisecond}, Pipeline{From: sleepCmd(), To: Cmd{Name: "cat"}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			start := time.Now()
			res, err := tc.local.RunPipeline(context.Background(), tc.pipe)
			if d := time.Since(start); d > 5*time.Second {
				t.Errorf("RunPipeline took %v, want under 5s", d)
			}
			var ee *ExitError
			if !errors.As(err, &ee) || !ee.TimedOut {
				t.Fatalf("RunPipeline error = %v, want *ExitError with TimedOut", err)
			}
			if res.ExitCode != -1 {
				t.Errorf("RunPipeline ExitCode = %d, want -1", res.ExitCode)
			}
			if !errors.Is(err, ErrTimeout) {
				t.Errorf("errors.Is(%v, ErrTimeout) = false, want true", err)
			}
			if got, want := err.Error(), "Process killed due to timeout."; got != want {
				t.Errorf("err.Error() = %q, want %q", got, want)
			}
		})
	}
}

// scenario: Cancellation
func TestLocalRunPipeline_cancel(t *testing.T) {
	localSkipWindows(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	time.AfterFunc(100*time.Millisecond, cancel)
	start := time.Now()
	res, err := Local{}.RunPipeline(ctx, Pipeline{From: sleepCmd(), To: Cmd{Name: "cat"}})
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("RunPipeline took %v, want under 5s", d)
	}
	var ee *ExitError
	if !errors.As(err, &ee) || ee.TimedOut {
		t.Fatalf("RunPipeline error = %v, want *ExitError without TimedOut", err)
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("errors.Is(%v, context.Canceled) = false, want true", err)
	}
	if res.ExitCode != -1 {
		t.Errorf("RunPipeline ExitCode = %d, want -1", res.ExitCode)
	}
}

func TestLocalRunPipeline_invalid(t *testing.T) {
	localSkipWindows(t)
	p := Pipeline{From: Cmd{Name: "printf", Args: []string{"x"}}, To: Cmd{Name: "cat", Stdin: strings.NewReader("y")}}
	res, err := Local{}.RunPipeline(context.Background(), p)
	var ee *ExitError
	if err == nil || errors.As(err, &ee) {
		t.Fatalf("RunPipeline(To.Stdin set) error = %v, want a plain error", err)
	}
	if res.ExitCode != -1 {
		t.Errorf("RunPipeline(To.Stdin set) ExitCode = %d, want -1", res.ExitCode)
	}
}

// scenario: start failure of either stage is a plain error and kills the other
func TestLocalRunPipeline_startFailure(t *testing.T) {
	localSkipWindows(t)
	bad := Cmd{Name: "/tarn-no-such-binary"}
	tests := []struct {
		name string
		pipe Pipeline
	}{
		{"From", Pipeline{From: bad, To: Cmd{Name: "cat"}}},
		{"To", Pipeline{From: sleepCmd(), To: bad}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			start := time.Now()
			res, err := Local{}.RunPipeline(context.Background(), tc.pipe)
			if d := time.Since(start); d > 5*time.Second {
				t.Errorf("RunPipeline took %v, want under 5s", d)
			}
			var ee *ExitError
			if err == nil || errors.As(err, &ee) {
				t.Fatalf("RunPipeline error = %v, want a plain error", err)
			}
			if res.ExitCode != -1 {
				t.Errorf("RunPipeline ExitCode = %d, want -1", res.ExitCode)
			}
		})
	}
}
