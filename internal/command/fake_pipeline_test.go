package command

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

var fakePipelineArgv = []string{"zfs", "send", "tank/a@s", "|", "zfs", "receive", "tank/b"}

func fakePipeline() Pipeline {
	return Pipeline{
		From: Cmd{Name: "zfs", Args: []string{"send", "tank/a@s"}},
		To:   Cmd{Name: "zfs", Args: []string{"receive", "tank/b"}},
	}
}

func TestFakeRunPipeline_matched(t *testing.T) { // scenario: Matched pipeline
	tb := &fakeRecordingTB{TB: t}
	f := NewFake(tb)
	f.Expect(Expectation{Argv: fakePipelineArgv, Result: Result{Stdout: []byte("ok")}})

	res, err := f.RunPipeline(context.Background(), fakePipeline())
	if err != nil {
		t.Fatalf("RunPipeline() error = %v, want nil", err)
	}
	if diff := cmp.Diff(Result{Stdout: []byte("ok")}, res); diff != "" {
		t.Errorf("RunPipeline() result (-want +got):\n%s", diff)
	}
	type nameArgs struct {
		Name string
		Args []string
	}
	var got []nameArgs
	for _, c := range f.Calls() {
		got = append(got, nameArgs{c.Cmd.Name, c.Cmd.Args})
	}
	want := []nameArgs{
		{"zfs", []string{"send", "tank/a@s"}},
		{"zfs", []string{"receive", "tank/b"}},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("Calls() (-want +got):\n%s", diff)
	}
	fakeWantNoErrors(t, tb)
}

func TestFakeRunPipeline_unexpected(t *testing.T) { // scenario: Unexpected pipeline
	tb := &fakeRecordingTB{TB: t}
	f := NewFake(tb)

	_, err := f.RunPipeline(context.Background(), fakePipeline())
	if !errors.Is(err, ErrUnexpectedCall) {
		t.Errorf("RunPipeline() error = %v, want ErrUnexpectedCall", err)
	}
	errs := tb.errors()
	if len(errs) != 1 || !strings.Contains(errs[0], "zfs send tank/a@s | zfs receive tank/b") {
		t.Errorf("recorded errors = %q, want one naming the pipeline", errs)
	}
}

func TestFakeRunPipeline_lenient(t *testing.T) {
	tb := &fakeRecordingTB{TB: t}
	f := NewFake(tb, Lenient())

	res, err := f.RunPipeline(context.Background(), fakePipeline())
	if !errors.Is(err, ErrUnexpectedCall) {
		t.Errorf("RunPipeline() error = %v, want ErrUnexpectedCall", err)
	}
	if res.ExitCode != -1 {
		t.Errorf("RunPipeline() ExitCode = %d, want -1", res.ExitCode)
	}
	fakeWantNoErrors(t, tb)
}

func TestFakeRunPipeline_stdin(t *testing.T) {
	run := func(t *testing.T, in string) (*Fake, *fakeRecordingTB, error) {
		t.Helper()
		tb := &fakeRecordingTB{TB: t}
		f := NewFake(tb)
		f.Expect(Expectation{Argv: fakePipelineArgv, Stdin: fakeStr("data")})
		p := fakePipeline()
		p.From.Stdin = strings.NewReader(in)
		_, err := f.RunPipeline(context.Background(), p)
		return f, tb, err
	}

	t.Run("match", func(t *testing.T) {
		f, tb, err := run(t, "data")
		if err != nil {
			t.Fatalf("RunPipeline() error = %v, want nil", err)
		}
		calls := f.Calls()
		if len(calls) != 2 {
			t.Fatalf("len(Calls()) = %d, want 2", len(calls))
		}
		if got := string(calls[0].Stdin); got != "data" {
			t.Errorf("Calls()[0].Stdin = %q, want %q", got, "data")
		}
		if len(calls[1].Stdin) != 0 {
			t.Errorf("Calls()[1].Stdin = %q, want empty", calls[1].Stdin)
		}
		fakeWantNoErrors(t, tb)
	})

	t.Run("mismatch", func(t *testing.T) {
		_, tb, err := run(t, "other")
		if !errors.Is(err, ErrUnexpectedCall) {
			t.Errorf("RunPipeline() error = %v, want ErrUnexpectedCall", err)
		}
		if len(tb.errors()) != 1 {
			t.Errorf("recorded errors = %q, want one", tb.errors())
		}
	})
}

func TestFakeRunPipeline_results(t *testing.T) {
	t.Run("exit code", func(t *testing.T) {
		tb := &fakeRecordingTB{TB: t}
		f := NewFake(tb)
		want := Result{Stderr: []byte("boom"), ExitCode: 1}
		f.Expect(Expectation{Argv: fakePipelineArgv, Result: want})

		res, err := f.RunPipeline(context.Background(), fakePipeline())
		var ee *ExitError
		if !errors.As(err, &ee) {
			t.Fatalf("RunPipeline() error = %v, want *ExitError", err)
		}
		if diff := cmp.Diff(want, ee.Result); diff != "" {
			t.Errorf("ExitError.Result (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff(want, res); diff != "" {
			t.Errorf("RunPipeline() result (-want +got):\n%s", diff)
		}
		fakeWantNoErrors(t, tb)
	})

	t.Run("canned error", func(t *testing.T) {
		tb := &fakeRecordingTB{TB: t}
		f := NewFake(tb)
		boom := errors.New("boom")
		f.Expect(Expectation{Argv: fakePipelineArgv, Err: boom})

		res, err := f.RunPipeline(context.Background(), fakePipeline())
		if !errors.Is(err, boom) {
			t.Errorf("RunPipeline() error = %v, want %v", err, boom)
		}
		if res.ExitCode != -1 {
			t.Errorf("RunPipeline() ExitCode = %d, want -1", res.ExitCode)
		}
		fakeWantNoErrors(t, tb)
	})
}

func TestFakeRunPipeline_invalid(t *testing.T) {
	tb := &fakeRecordingTB{TB: t}
	f := NewFake(tb)
	f.Expect(Expectation{Argv: fakePipelineArgv})
	p := fakePipeline()
	p.To.Dir = "/x"

	res, err := f.RunPipeline(context.Background(), p)
	if err == nil || errors.Is(err, ErrUnexpectedCall) {
		t.Errorf("RunPipeline() error = %v, want a validation error", err)
	}
	if res.ExitCode != -1 {
		t.Errorf("RunPipeline() ExitCode = %d, want -1", res.ExitCode)
	}
	if n := len(f.Calls()); n != 0 {
		t.Errorf("len(Calls()) = %d, want 0", n)
	}
	// The expectation is still unconsumed: the valid pipeline matches it.
	if _, err := f.RunPipeline(context.Background(), fakePipeline()); err != nil {
		t.Errorf("RunPipeline() after invalid error = %v, want nil", err)
	}
	fakeWantNoErrors(t, tb)
}

func TestFakeRunPipeline_cancelled(t *testing.T) {
	tb := &fakeRecordingTB{TB: t}
	f := NewFake(tb, Lenient())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := f.RunPipeline(ctx, fakePipeline()); !errors.Is(err, context.Canceled) {
		t.Errorf("RunPipeline() error = %v, want context.Canceled", err)
	}
	if n := len(f.Calls()); n != 0 {
		t.Errorf("len(Calls()) = %d, want 0", n)
	}
}
