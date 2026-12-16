package command

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// Fake is a scripted [Runner] for tests: it is the test seam of docs/testing.md section 1 and
// ADR 0012. Calls are matched against [Expectation] values by exact argv (and optionally stdin)
// and answered with canned results. It also implements [PipeRunner]: a pipeline is scripted as
// one Expectation whose Argv is From's argv, "|", then To's argv. It is safe for concurrent use
// and starts no goroutines.
type Fake struct {
	tb      testing.TB
	ordered bool
	lenient bool

	mu    sync.Mutex
	exps  []*fakeEntry
	calls []Call
}

type fakeEntry struct {
	Expectation
	consumed bool
}

var (
	_ Runner     = (*Fake)(nil)
	_ PipeRunner = (*Fake)(nil)
)

// FakeOption configures [NewFake].
type FakeOption func(*Fake)

// Ordered makes every call match the next unconsumed expectation instead of the first
// unconsumed one that fits.
func Ordered() FakeOption { return func(f *Fake) { f.ordered = true } }

// Lenient stops the Fake from reporting unexpected calls and unconsumed expectations to the
// test. Unexpected calls still return an error wrapping [ErrUnexpectedCall].
func Lenient() FakeOption { return func(f *Fake) { f.lenient = true } }

// Expectation is one scripted call. It is consumed by exactly one matching call.
type Expectation struct {
	// Argv is [Name, Args...], matched exactly.
	Argv []string
	// Stdin, when non-nil, must equal the call's full standard input; nil does not match stdin.
	Stdin *string
	// Result is returned for a matching call. A non-zero ExitCode also returns an *ExitError.
	Result Result
	// Err, when non-nil, is returned as the error and Result.ExitCode is forced to -1.
	Err error
}

// Call is one call received by a [Fake].
type Call struct {
	// Cmd is the received command with Stdin set to nil.
	Cmd Cmd
	// Stdin holds the bytes read from the command's standard input.
	Stdin []byte
}

// NewFake returns a Fake that reports to tb. Unless [Lenient] is given, it reports unexpected
// calls with tb.Errorf and, through tb.Cleanup, every expectation left unconsumed.
func NewFake(tb testing.TB, opts ...FakeOption) *Fake {
	tb.Helper()
	f := &Fake{tb: tb}
	for _, o := range opts {
		o(f)
	}
	tb.Cleanup(f.checkConsumed)
	return f
}

// Expect appends expectations to the script.
func (f *Fake) Expect(e ...Expectation) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, x := range e {
		x.Argv = slices.Clone(x.Argv)
		x.Result = fakeCopyResult(x.Result)
		f.exps = append(f.exps, &fakeEntry{Expectation: x})
	}
}

// Calls returns a copy of every call received so far, in order, expected or not.
func (f *Fake) Calls() []Call {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]Call, len(f.calls))
	for i, c := range f.calls {
		out[i] = fakeCopyCall(c)
	}
	return out
}

// Run implements [Runner]. A cancelled ctx or a NUL byte in the argv returns an error without
// recording or consuming anything.
func (f *Fake) Run(ctx context.Context, c Cmd) (Result, error) {
	f.tb.Helper()
	if err := ctx.Err(); err != nil {
		return Result{ExitCode: -1}, err
	}
	argv := append([]string{c.Name}, c.Args...)
	for _, a := range argv {
		if strings.ContainsRune(a, 0) {
			return Result{ExitCode: -1}, errors.New("command: NUL byte in command name or arguments")
		}
	}
	var stdin []byte
	if c.Stdin != nil {
		var err error
		if stdin, err = io.ReadAll(c.Stdin); err != nil {
			return Result{ExitCode: -1}, fmt.Errorf("command: read stdin: %w", err)
		}
	}

	return f.answer(argv, stdin, Call{Cmd: fakeStoredCmd(c), Stdin: slices.Clone(stdin)})
}

// RunPipeline implements [PipeRunner]. A pipeline is scripted as one [Expectation] whose Argv is
// From's argv, "|", then To's argv; Expectation.Stdin is matched against From.Stdin. It records
// two calls, From then To. A cancelled ctx or an invalid pipeline returns an error without
// recording or consuming anything.
func (f *Fake) RunPipeline(ctx context.Context, p Pipeline) (Result, error) {
	f.tb.Helper()
	if err := ctx.Err(); err != nil {
		return Result{ExitCode: -1}, err
	}
	if err := p.Validate(); err != nil {
		return Result{ExitCode: -1}, err
	}
	argv := append([]string{p.From.Name}, p.From.Args...)
	argv = append(argv, "|", p.To.Name)
	argv = append(argv, p.To.Args...)
	var stdin []byte
	if p.From.Stdin != nil {
		var err error
		if stdin, err = io.ReadAll(p.From.Stdin); err != nil {
			return Result{ExitCode: -1}, fmt.Errorf("command: read stdin: %w", err)
		}
	}
	return f.answer(argv, stdin,
		Call{Cmd: fakeStoredCmd(p.From), Stdin: slices.Clone(stdin)},
		Call{Cmd: fakeStoredCmd(p.To)})
}

// fakeStoredCmd returns c as recorded in a [Call]: Stdin dropped, slices cloned.
func fakeStoredCmd(c Cmd) Cmd {
	c.Stdin = nil
	c.Args = slices.Clone(c.Args)
	c.Env = slices.Clone(c.Env)
	return c
}

// answer records calls, matches argv and stdin against the script and returns the canned
// outcome. It is the shared tail of Run and RunPipeline.
func (f *Fake) answer(argv []string, stdin []byte, calls ...Call) (Result, error) {
	f.tb.Helper()
	f.mu.Lock()
	f.calls = append(f.calls, calls...)
	e, msg := f.match(argv, stdin)
	var exp Expectation
	if e != nil {
		e.consumed = true
		exp = e.Expectation
	}
	f.mu.Unlock()

	if e == nil {
		if !f.lenient {
			f.tb.Errorf("command.Fake: %s", msg)
		}
		return Result{ExitCode: -1}, fmt.Errorf("%w: %s", ErrUnexpectedCall, strings.Join(argv, " "))
	}
	res := fakeCopyResult(exp.Result)
	if exp.Err != nil {
		res.ExitCode = -1
		return res, exp.Err
	}
	if res.ExitCode != 0 {
		return res, &ExitError{Result: fakeCopyResult(res)}
	}
	return res, nil
}

// match finds the expectation for a call, or describes why none fits. The caller holds f.mu.
func (f *Fake) match(argv []string, stdin []byte) (*fakeEntry, string) {
	got := strconv.Quote(strings.Join(argv, " "))
	var stdinDiffers bool
	for _, e := range f.exps {
		if e.consumed {
			continue
		}
		if slices.Equal(e.Argv, argv) {
			if e.Stdin == nil || *e.Stdin == string(stdin) {
				return e, ""
			}
			stdinDiffers = true
		}
		if f.ordered {
			want := strconv.Quote(strings.Join(e.Argv, " "))
			if stdinDiffers {
				return nil, fmt.Sprintf("unexpected call %s: stdin %s differs from expected %s",
					got, fakeQuote(stdin), fakeQuote([]byte(*e.Stdin)))
			}
			return nil, fmt.Sprintf("unexpected call %s, want %s", got, want)
		}
	}
	if stdinDiffers {
		return nil, fmt.Sprintf("unexpected call %s: stdin %s differs from expected", got, fakeQuote(stdin))
	}
	if f.ordered {
		return nil, fmt.Sprintf("unexpected call %s, want no more calls", got)
	}
	return nil, fmt.Sprintf("unexpected call %s", got)
}

func (f *Fake) checkConsumed() {
	if f.lenient {
		return
	}
	f.mu.Lock()
	var left []string
	for _, e := range f.exps {
		if !e.consumed {
			left = append(left, strings.Join(e.Argv, " "))
		}
	}
	f.mu.Unlock()
	for _, argv := range left {
		f.tb.Errorf("command.Fake: expectation not consumed: %s", strconv.Quote(argv))
	}
}

func fakeQuote(b []byte) string {
	const limit = 64
	if len(b) > limit {
		return strconv.Quote(string(b[:limit])) + "..."
	}
	return strconv.Quote(string(b))
}

func fakeCopyResult(r Result) Result {
	r.Stdout = slices.Clone(r.Stdout)
	r.Stderr = slices.Clone(r.Stderr)
	return r
}

func fakeCopyCall(c Call) Call {
	c.Cmd.Args = slices.Clone(c.Cmd.Args)
	c.Cmd.Env = slices.Clone(c.Cmd.Env)
	c.Stdin = slices.Clone(c.Stdin)
	return c
}
