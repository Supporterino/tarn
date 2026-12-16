package command

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

func localSkipWindows(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs POSIX tools")
	}
}

func TestLocalArgv(t *testing.T) {
	tests := []struct {
		name  string
		local Local
		cmd   Cmd
		want  []string
	}{
		// scenario: Default sudo path
		{"sudo default path", Local{}, Cmd{Name: "zfs", Args: []string{"list"}, Sudo: true}, []string{"sudo", "-n", "zfs", "list"}},
		// scenario: Configured sudo path
		{"sudo custom path", Local{SudoPath: "/usr/local/bin/sudo"}, Cmd{Name: "zfs", Args: []string{"list"}, Sudo: true}, []string{"/usr/local/bin/sudo", "-n", "zfs", "list"}},
		// scenario: No sudo
		{"no sudo", Local{}, Cmd{Name: "zfs", Args: []string{"list"}}, []string{"zfs", "list"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if diff := cmp.Diff(tc.want, tc.local.argv(tc.cmd)); diff != "" {
				t.Errorf("argv(%+v) mismatch (-want +got):\n%s", tc.cmd, diff)
			}
		})
	}
}

func TestEffectiveTimeout(t *testing.T) {
	tests := []struct {
		cmd, def, want time.Duration
	}{
		{time.Second, time.Minute, time.Second},
		{0, time.Minute, time.Minute},
		{0, 0, 0},
		{-1, time.Minute, 0},
	}
	for _, tc := range tests {
		if got := effectiveTimeout(tc.cmd, tc.def); got != tc.want {
			t.Errorf("effectiveTimeout(%v, %v) = %v, want %v", tc.cmd, tc.def, got, tc.want)
		}
	}
}

func TestLocalRun_shellMetacharactersAreLiteral(t *testing.T) { // scenario: Argument with shell metacharacters is passed verbatim
	localSkipWindows(t)
	const arg = `a b;$(x)|'"`
	res, err := Local{}.Run(t.Context(), Cmd{Name: "printf", Args: []string{"%s", arg}})
	if err != nil {
		t.Fatalf("Run(printf) error = %v", err)
	}
	if string(res.Stdout) != arg || res.ExitCode != 0 {
		t.Errorf("Run(printf) = %q exit %d, want %q exit 0", res.Stdout, res.ExitCode, arg)
	}
}

func TestLocalRun_nulByteRejected(t *testing.T) { // scenario: Argument containing a NUL byte is rejected
	localSkipWindows(t)
	for _, c := range []Cmd{
		{Name: "tr\x00ue"},
		{Name: "true", Args: []string{"a\x00b"}},
		{Name: "true", Env: []string{"A=b\x00"}},
		{Name: "true", Dir: "/\x00"},
	} {
		res, err := Local{}.Run(t.Context(), c)
		var ee *ExitError
		if err == nil || errors.As(err, &ee) || res.ExitCode != -1 {
			t.Errorf("Run(%+v) = exit %d, %v; want plain error and exit -1", c, res.ExitCode, err)
		}
	}
}

func TestLocalRun_exitCodes(t *testing.T) {
	localSkipWindows(t)
	// scenario: true exits 0
	res, err := Local{}.Run(t.Context(), Cmd{Name: "true"})
	if err != nil || res.ExitCode != 0 {
		t.Errorf("Run(true) = exit %d, %v; want exit 0, nil", res.ExitCode, err)
	}

	// scenario: false exits 1
	res, err = Local{}.Run(t.Context(), Cmd{Name: "false"})
	var ee *ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("Run(false) error = %v, want *ExitError", err)
	}
	if ee.Result.ExitCode != 1 || res.ExitCode != 1 || ee.TimedOut {
		t.Errorf("Run(false) exit = %d/%d timedOut=%v, want 1/1 false", ee.Result.ExitCode, res.ExitCode, ee.TimedOut)
	}
}

func TestLocalRun_startFailure(t *testing.T) { // scenario: Missing program
	localSkipWindows(t)
	res, err := Local{}.Run(t.Context(), Cmd{Name: "tarn-no-such-program-xyz"})
	var ee *ExitError
	if errors.As(err, &ee) {
		t.Errorf("Run(missing program) error is *ExitError: %v", err)
	}
	if !errors.Is(err, exec.ErrNotFound) {
		t.Errorf("Run(missing program) error = %v, want exec.ErrNotFound", err)
	}
	if res.ExitCode != -1 {
		t.Errorf("Run(missing program) exit = %d, want -1", res.ExitCode)
	}

	res, err = Local{}.Run(t.Context(), Cmd{Name: "true", Dir: filepath.Join(t.TempDir(), "missing")})
	if err == nil || errors.As(err, &ee) || res.ExitCode != -1 {
		t.Errorf("Run(true, bad Dir) = exit %d, %v; want plain error and exit -1", res.ExitCode, err)
	}
}

func TestLocalRun_errorTextHasNoArguments(t *testing.T) { // scenario: Error text excludes arguments
	localSkipWindows(t)
	_, err := Local{}.Run(t.Context(), Cmd{Name: "false", Args: []string{"--password", "hunter2"}})
	if err == nil || err.Error() != "exit code 1" {
		t.Errorf("Run(false --password ...) error = %v, want %q", err, "exit code 1")
	}
}

func TestLocalRun_stdin(t *testing.T) { // scenario: Stdin is delivered
	localSkipWindows(t)
	res, err := Local{}.Run(t.Context(), Cmd{Name: "cat", Stdin: strings.NewReader("line1\nline2\n")})
	if err != nil || string(res.Stdout) != "line1\nline2\n" {
		t.Errorf("Run(cat) = %q, %v; want %q, nil", res.Stdout, err, "line1\nline2\n")
	}
}

func TestLocalRun_separateStderr(t *testing.T) { // scenario: Stdout and stderr are separate
	localSkipWindows(t)
	const missing = "/tarn-no-such-file"
	res, err := Local{}.Run(t.Context(), Cmd{Name: "cat", Args: []string{missing}})
	var ee *ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("Run(cat %s) error = %v, want *ExitError", missing, err)
	}
	if len(res.Stdout) != 0 || !strings.Contains(string(res.Stderr), missing) {
		t.Errorf("Run(cat %s) stdout=%q stderr=%q, want empty stdout and stderr naming the file", missing, res.Stdout, res.Stderr)
	}
}

func TestLocalRun_env(t *testing.T) { // scenario: Env is appended
	localSkipWindows(t)
	res, err := Local{}.Run(t.Context(), Cmd{Name: "printenv", Args: []string{"TARN_TEST_VAR"}, Env: []string{"TARN_TEST_VAR=abc"}})
	if err != nil || string(res.Stdout) != "abc\n" {
		t.Errorf("Run(printenv) = %q, %v; want %q, nil", res.Stdout, err, "abc\n")
	}
}

func TestLocalRun_dir(t *testing.T) { // scenario: Dir is honoured
	localSkipWindows(t)
	dir := t.TempDir()
	res, err := Local{}.Run(t.Context(), Cmd{Name: "pwd", Dir: dir})
	if err != nil {
		t.Fatalf("Run(pwd) error = %v", err)
	}
	got, err := filepath.EvalSymlinks(strings.TrimSpace(string(res.Stdout)))
	if err != nil {
		t.Fatalf("EvalSymlinks(%q) error = %v", res.Stdout, err)
	}
	want, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatalf("EvalSymlinks(%q) error = %v", dir, err)
	}
	if got != want {
		t.Errorf("Run(pwd, Dir) = %q, want %q", got, want)
	}
}

func TestLocalRun_timeout(t *testing.T) {
	localSkipWindows(t)
	tests := []struct {
		name  string
		local Local
		cmd   Cmd
	}{
		{"scenario: Cmd timeout fires", Local{}, Cmd{Name: "sleep", Args: []string{"30"}, Timeout: 100 * time.Millisecond}},
		{"scenario: Runner default timeout applies", Local{DefaultTimeout: 100 * time.Millisecond}, Cmd{Name: "sleep", Args: []string{"30"}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			start := time.Now()
			res, err := tc.local.Run(t.Context(), tc.cmd)
			if d := time.Since(start); d > 5*time.Second {
				t.Errorf("Run(sleep 30) took %v, want < 5s", d)
			}
			var ee *ExitError
			if !errors.As(err, &ee) || !ee.TimedOut {
				t.Fatalf("Run(sleep 30) error = %v, want timed out *ExitError", err)
			}
			if res.ExitCode != -1 || !errors.Is(err, ErrTimeout) || err.Error() != "Process killed due to timeout." {
				t.Errorf("Run(sleep 30) exit=%d err=%q, want -1, ErrTimeout, timeout text", res.ExitCode, err)
			}
		})
	}
}

func TestLocalRun_negativeTimeoutDisablesDefault(t *testing.T) { // scenario: Negative timeout disables the default
	localSkipWindows(t)
	_, err := Local{DefaultTimeout: time.Nanosecond}.Run(t.Context(), Cmd{Name: "true", Timeout: -1})
	if err != nil {
		t.Errorf("Run(true, Timeout -1) error = %v, want nil", err)
	}
}

func TestLocalRun_cancel(t *testing.T) { // scenario: Cancel while running
	localSkipWindows(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	time.AfterFunc(100*time.Millisecond, cancel)

	start := time.Now()
	res, err := Local{}.Run(ctx, Cmd{Name: "sleep", Args: []string{"30"}})
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("Run(sleep 30) took %v after cancel, want < 5s", d)
	}
	var ee *ExitError
	if !errors.As(err, &ee) || ee.TimedOut || !errors.Is(err, context.Canceled) || res.ExitCode != -1 {
		t.Errorf("Run(sleep 30) after cancel = exit %d, %v; want canceled *ExitError, not timed out, exit -1", res.ExitCode, err)
	}
}

func TestLocalRun_callerDeadline(t *testing.T) {
	localSkipWindows(t)
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	_, err := Local{}.Run(ctx, Cmd{Name: "sleep", Args: []string{"30"}, Timeout: time.Minute})
	var ee *ExitError
	if !errors.As(err, &ee) || ee.TimedOut || !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Run(sleep 30) with caller deadline error = %v, want DeadlineExceeded *ExitError, not timed out", err)
	}
}

func TestLocalRun_contextDoneBeforeStart(t *testing.T) { // scenario: Context already cancelled
	localSkipWindows(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	res, err := Local{}.Run(ctx, Cmd{Name: "true"})
	if !errors.Is(err, context.Canceled) || res.ExitCode != -1 {
		t.Errorf("Run(true) with canceled ctx = exit %d, %v; want exit -1 and context.Canceled", res.ExitCode, err)
	}
}
