package command

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
)

// fakeRecordingTB records Errorf calls and cleanups instead of failing the real test.
type fakeRecordingTB struct {
	testing.TB
	mu       sync.Mutex
	errs     []string
	cleanups []func()
}

func (r *fakeRecordingTB) Errorf(format string, args ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.errs = append(r.errs, fmt.Sprintf(format, args...))
}

func (r *fakeRecordingTB) Cleanup(f func()) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cleanups = append(r.cleanups, f)
}

func (r *fakeRecordingTB) Helper() {}

func (r *fakeRecordingTB) runCleanups() {
	r.mu.Lock()
	fs := r.cleanups
	r.cleanups = nil
	r.mu.Unlock()
	for i := len(fs) - 1; i >= 0; i-- {
		fs[i]()
	}
}

func (r *fakeRecordingTB) errors() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.errs...)
}

func fakeStr(s string) *string { return &s }

func fakeRun(t *testing.T, f *Fake, name string, args ...string) (Result, error) {
	t.Helper()
	return f.Run(context.Background(), Cmd{Name: name, Args: args})
}

func fakeWantNoErrors(t *testing.T, tb *fakeRecordingTB) {
	t.Helper()
	tb.runCleanups()
	if errs := tb.errors(); len(errs) != 0 {
		t.Errorf("recorded errors = %q, want none", errs)
	}
}

func TestFakeUnorderedMatching(t *testing.T) { // scenario: Unordered matching
	tb := &fakeRecordingTB{TB: t}
	f := NewFake(tb)
	f.Expect(
		Expectation{Argv: []string{"zfs", "list"}, Result: Result{Stdout: []byte("zfs-out")}},
		Expectation{Argv: []string{"zpool", "list"}, Result: Result{Stdout: []byte("zpool-out")}},
	)
	for _, tc := range []struct{ name, out string }{{"zpool", "zpool-out"}, {"zfs", "zfs-out"}} {
		res, err := fakeRun(t, f, tc.name, "list")
		if err != nil || string(res.Stdout) != tc.out {
			t.Errorf("Run(%s list) = %q, %v, want %q, nil", tc.name, res.Stdout, err, tc.out)
		}
	}
	fakeWantNoErrors(t, tb)
}

func TestFakeOrderedMismatchFails(t *testing.T) { // scenario: Ordered mismatch fails
	tb := &fakeRecordingTB{TB: t}
	f := NewFake(tb, Ordered())
	f.Expect(
		Expectation{Argv: []string{"zfs", "list"}},
		Expectation{Argv: []string{"zpool", "list"}},
	)
	_, err := fakeRun(t, f, "zpool", "list")
	if !errors.Is(err, ErrUnexpectedCall) {
		t.Errorf("Run(zpool list) error = %v, want ErrUnexpectedCall", err)
	}
	errs := tb.errors()
	if len(errs) != 1 || !strings.Contains(errs[0], "zpool list") || !strings.Contains(errs[0], "zfs list") {
		t.Errorf("recorded errors = %q, want one naming zpool list and zfs list", errs)
	}
	// The expected entry was not consumed: in order calls still work.
	for _, n := range []string{"zfs", "zpool"} {
		if _, err := fakeRun(t, f, n, "list"); err != nil {
			t.Errorf("Run(%s list) error = %v, want nil", n, err)
		}
	}
}

func TestFakeStdinMustMatch(t *testing.T) { // scenario: Stdin must match
	tests := []struct {
		name string
		opts []FakeOption
	}{{"unordered", nil}, {"ordered", []FakeOption{Ordered()}}}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tb := &fakeRecordingTB{TB: t}
			f := NewFake(tb, tc.opts...)
			f.Expect(Expectation{Argv: []string{"targetcli"}, Stdin: fakeStr("ls\n")})
			_, err := f.Run(context.Background(), Cmd{Name: "targetcli", Stdin: strings.NewReader("exit\n")})
			if !errors.Is(err, ErrUnexpectedCall) {
				t.Errorf("Run(targetcli, bad stdin) error = %v, want ErrUnexpectedCall", err)
			}
			errs := tb.errors()
			if len(errs) != 1 || !strings.Contains(errs[0], "stdin") {
				t.Errorf("recorded errors = %q, want one mentioning stdin", errs)
			}
			if _, err := f.Run(context.Background(), Cmd{Name: "targetcli", Stdin: strings.NewReader("ls\n")}); err != nil {
				t.Errorf("Run(targetcli, good stdin) error = %v, want nil", err)
			}
		})
	}
}

func TestFakeStdinNotMatchedWhenNil(t *testing.T) {
	tb := &fakeRecordingTB{TB: t}
	f := NewFake(tb)
	f.Expect(Expectation{Argv: []string{"cat"}})
	if _, err := f.Run(context.Background(), Cmd{Name: "cat", Stdin: strings.NewReader("anything")}); err != nil {
		t.Errorf("Run(cat) error = %v, want nil", err)
	}
	fakeWantNoErrors(t, tb)
}

func TestFakeCannedResults(t *testing.T) {
	t.Run("scenario: Non-zero canned exit", func(t *testing.T) {
		tb := &fakeRecordingTB{TB: t}
		f := NewFake(tb)
		want := Result{Stderr: []byte("dataset does not exist"), ExitCode: 1}
		f.Expect(Expectation{Argv: []string{"zfs", "list"}, Result: want})
		res, err := fakeRun(t, f, "zfs", "list")
		if diff := cmp.Diff(want, res); diff != "" {
			t.Errorf("Run result (-want +got):\n%s", diff)
		}
		var ee *ExitError
		if !errors.As(err, &ee) {
			t.Fatalf("Run error = %v, want *ExitError", err)
		}
		if ee.Error() != "dataset does not exist (exit code 1)" {
			t.Errorf("ExitError text = %q", ee.Error())
		}
		if diff := cmp.Diff(&ExitError{Result: want}, ee); diff != "" {
			t.Errorf("ExitError (-want +got):\n%s", diff)
		}
		fakeWantNoErrors(t, tb)
	})
	t.Run("scenario: Start failure", func(t *testing.T) {
		tb := &fakeRecordingTB{TB: t}
		f := NewFake(tb)
		f.Expect(Expectation{Argv: []string{"zfs"}, Result: Result{Stdout: []byte("x")}, Err: exec.ErrNotFound})
		res, err := fakeRun(t, f, "zfs")
		if !errors.Is(err, exec.ErrNotFound) || res.ExitCode != -1 {
			t.Errorf("Run = %+v, %v, want ExitCode -1 and exec.ErrNotFound", res, err)
		}
		fakeWantNoErrors(t, tb)
	})
	t.Run("cancelled context consumes and records nothing", func(t *testing.T) {
		tb := &fakeRecordingTB{TB: t}
		f := NewFake(tb)
		f.Expect(Expectation{Argv: []string{"zfs"}})
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		res, err := f.Run(ctx, Cmd{Name: "zfs"})
		if !errors.Is(err, context.Canceled) || res.ExitCode != -1 {
			t.Errorf("Run = %+v, %v, want -1 and context.Canceled", res, err)
		}
		if n := len(f.Calls()); n != 0 {
			t.Errorf("len(Calls()) = %d, want 0", n)
		}
		if _, err := fakeRun(t, f, "zfs"); err != nil {
			t.Errorf("Run after cancel error = %v, want nil (expectation unconsumed)", err)
		}
		fakeWantNoErrors(t, tb)
	})
	t.Run("NUL byte is rejected without recording", func(t *testing.T) {
		tb := &fakeRecordingTB{TB: t}
		f := NewFake(tb, Lenient())
		_, err := fakeRun(t, f, "zfs", "a\x00b")
		var ee *ExitError
		if err == nil || errors.As(err, &ee) || errors.Is(err, ErrUnexpectedCall) {
			t.Errorf("Run error = %v, want plain non-ExitError error", err)
		}
		if n := len(f.Calls()); n != 0 {
			t.Errorf("len(Calls()) = %d, want 0", n)
		}
	})
	t.Run("returned bytes are copies", func(t *testing.T) {
		f := NewFake(&fakeRecordingTB{TB: t})
		f.Expect(
			Expectation{Argv: []string{"a"}, Result: Result{Stdout: []byte("abc")}},
		)
		res, _ := fakeRun(t, f, "a")
		res.Stdout[0] = 'X'
		if got := string(f.exps[0].Result.Stdout); got != "abc" {
			t.Errorf("expectation stdout = %q after caller mutation, want abc", got)
		}
	})
}

func TestFakeStrictMode(t *testing.T) {
	t.Run("scenario: Unexpected call in strict mode", func(t *testing.T) {
		tb := &fakeRecordingTB{TB: t}
		f := NewFake(tb)
		_, err := fakeRun(t, f, "zfs", "destroy", "tank/a")
		if !errors.Is(err, ErrUnexpectedCall) {
			t.Errorf("Run error = %v, want ErrUnexpectedCall", err)
		}
		errs := tb.errors()
		if len(errs) != 1 || !strings.Contains(errs[0], "zfs destroy tank/a") {
			t.Errorf("recorded errors = %q, want one naming zfs destroy tank/a", errs)
		}
	})
	t.Run("scenario: Unconsumed expectation at cleanup", func(t *testing.T) {
		tb := &fakeRecordingTB{TB: t}
		f := NewFake(tb)
		f.Expect(Expectation{Argv: []string{"zfs", "list"}})
		tb.runCleanups()
		errs := tb.errors()
		if len(errs) != 1 || !strings.Contains(errs[0], "zfs list") {
			t.Errorf("recorded errors = %q, want one naming zfs list", errs)
		}
	})
	t.Run("scenario: Lenient mode", func(t *testing.T) {
		tb := &fakeRecordingTB{TB: t}
		f := NewFake(tb, Lenient())
		f.Expect(Expectation{Argv: []string{"zfs", "list"}})
		_, err := fakeRun(t, f, "zpool", "status")
		if !errors.Is(err, ErrUnexpectedCall) {
			t.Errorf("Run error = %v, want ErrUnexpectedCall", err)
		}
		fakeWantNoErrors(t, tb)
	})
}

func TestFakeCallsRecorded(t *testing.T) { // scenario: Calls are recorded with flags
	f := NewFake(&fakeRecordingTB{TB: t}, Lenient())
	args := []string{"list"}
	_, _ = f.Run(context.Background(), Cmd{
		Name: "zfs", Args: args, Sudo: true, Env: []string{"A=b"}, Dir: "/d", Timeout: 5,
		Stdin: strings.NewReader("x"),
	})
	args[0] = "mutated"
	want := []Call{{
		Cmd:   Cmd{Name: "zfs", Args: []string{"list"}, Sudo: true, Env: []string{"A=b"}, Dir: "/d", Timeout: 5},
		Stdin: []byte("x"),
	}}
	got := f.Calls()
	if diff := cmp.Diff(want, got, cmpopts.EquateEmpty()); diff != "" {
		t.Errorf("Calls() (-want +got):\n%s", diff)
	}
	got[0].Cmd.Args[0] = "changed"
	if f.Calls()[0].Cmd.Args[0] != "list" {
		t.Error("Calls() returned a view of internal state, want a copy")
	}
}

func TestFakeConcurrentCalls(t *testing.T) { // scenario: Concurrent calls
	f := NewFake(&fakeRecordingTB{TB: t}, Lenient())
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = f.Run(context.Background(), Cmd{Name: "zfs", Args: []string{"list"}, Stdin: strings.NewReader("in")})
			_ = f.Calls()
		}()
	}
	wg.Wait()
	if n := len(f.Calls()); n != 20 {
		t.Errorf("len(Calls()) = %d, want 20", n)
	}
}

func TestFakeOutput(t *testing.T) {
	t.Run("scenario: Stdout returned on success", func(t *testing.T) {
		f := NewFake(&fakeRecordingTB{TB: t})
		f.Expect(Expectation{Argv: []string{"zfs", "list"}, Result: Result{Stdout: []byte("tank\n")}})
		out, err := Output(context.Background(), f, Cmd{Name: "zfs", Args: []string{"list"}})
		if err != nil || string(out) != "tank\n" {
			t.Errorf("Output = %q, %v, want %q, nil", out, err, "tank\n")
		}
	})
	t.Run("scenario: Error returned on failure", func(t *testing.T) {
		f := NewFake(&fakeRecordingTB{TB: t})
		f.Expect(Expectation{Argv: []string{"zfs", "list"}, Result: Result{Stdout: []byte("partial"), Stderr: []byte("boom"), ExitCode: 1}})
		out, err := Output(context.Background(), f, Cmd{Name: "zfs", Args: []string{"list"}})
		var ee *ExitError
		if string(out) != "partial" || !errors.As(err, &ee) || ee.Error() != "boom (exit code 1)" {
			t.Errorf("Output = %q, %v, want %q and ExitError boom (exit code 1)", out, err, "partial")
		}
	})
}
