package zfs

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Supporterino/tarn/internal/command"
)

// pipeStub is a PipeRunner that records the pipeline it is given.
type pipeStub struct{ got command.Pipeline }

func (s *pipeStub) Run(context.Context, command.Cmd) (command.Result, error) {
	return command.Result{}, nil
}

func (s *pipeStub) RunPipeline(_ context.Context, p command.Pipeline) (command.Result, error) {
	s.got = p
	return command.Result{}, nil
}

// runOnly is a Runner that is not a PipeRunner.
type runOnly struct{ calls int }

func (r *runOnly) Run(context.Context, command.Cmd) (command.Result, error) {
	r.calls++
	return command.Result{}, nil
}

func TestSendReceive(t *testing.T) {
	ctx := context.Background()
	const exists = "cannot receive new filesystem stream: destination 'tank/b' exists\n"

	t.Run("scenario: zfs send and receive/Detached clone copy", func(t *testing.T) {
		f := command.NewFake(t)
		f.Expect(command.Expectation{Argv: []string{
			"/usr/bin/sudo", "-n", "/sbin/zfs", "send", "tank/a@s", "|",
			"/usr/bin/sudo", "-n", "/sbin/zfs", "receive", "tank/b"}})
		if err := New(f, Options{Sudo: true}).SendReceive(ctx, "tank/a@s", nil, "tank/b", nil); err != nil {
			t.Fatalf("SendReceive() error = %v", err)
		}
		if n := len(f.Calls()); n != 2 {
			t.Errorf("len(Calls()) = %d, want 2", n)
		}
	})

	for _, tc := range []struct {
		name         string
		opts         Options
		sendArgs     []string
		recvArgs     []string
		wantFrom     []string
		wantTo       []string
		wantTimeouts time.Duration
	}{
		{"chroot", Options{Chroot: "/host"}, nil, nil,
			[]string{"/usr/sbin/chroot", "/host", "/sbin/zfs", "send", "tank/a@s"},
			[]string{"/usr/sbin/chroot", "/host", "/sbin/zfs", "receive", "tank/b"}, DefaultTimeout},
		{"sudo and chroot", Options{Sudo: true, Chroot: "/host"}, nil, nil,
			[]string{"/usr/bin/sudo", "-n", "/usr/sbin/chroot", "/host", "/sbin/zfs", "send", "tank/a@s"},
			[]string{"/usr/bin/sudo", "-n", "/usr/sbin/chroot", "/host", "/sbin/zfs", "receive", "tank/b"}, DefaultTimeout},
		{"args placement and no timeout", Options{Timeout: -1}, []string{"-R"}, []string{"-F", "-u"},
			[]string{"/sbin/zfs", "send", "-R", "tank/a@s"},
			[]string{"/sbin/zfs", "receive", "-F", "-u", "tank/b"}, -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &pipeStub{}
			if err := New(s, tc.opts).SendReceive(ctx, "tank/a@s", tc.sendArgs, "tank/b", tc.recvArgs); err != nil {
				t.Fatalf("SendReceive() error = %v", err)
			}
			if got := append([]string{s.got.From.Name}, s.got.From.Args...); !slices.Equal(got, tc.wantFrom) {
				t.Errorf("From = %q, want %q", got, tc.wantFrom)
			}
			if got := append([]string{s.got.To.Name}, s.got.To.Args...); !slices.Equal(got, tc.wantTo) {
				t.Errorf("To = %q, want %q", got, tc.wantTo)
			}
			if s.got.Timeout != tc.wantTimeouts {
				t.Errorf("Pipeline.Timeout = %v, want %v", s.got.Timeout, tc.wantTimeouts)
			}
		})
	}

	t.Run("scenario: zfs send and receive/Destination exists", func(t *testing.T) {
		for _, idempotent := range []bool{false, true} {
			f := command.NewFake(t)
			f.Expect(command.Expectation{
				Argv:   []string{"/sbin/zfs", "send", "tank/a@s", "|", "/sbin/zfs", "receive", "tank/b"},
				Result: command.Result{ExitCode: 1, Stderr: []byte(exists)},
			})
			err := New(f, Options{Idempotent: idempotent}).SendReceive(ctx, "tank/a@s", nil, "tank/b", nil)
			if !errors.Is(err, ErrExists) {
				t.Fatalf("SendReceive(idempotent=%v) error = %v, want ErrExists", idempotent, err)
			}
			var ze *Error
			if !errors.As(err, &ze) || ze.Op != OpSendReceive {
				t.Errorf("SendReceive(idempotent=%v) error = %#v, want *Error with Op %q", idempotent, err, OpSendReceive)
			}
			if !strings.HasSuffix(err.Error(), "exists (exit code 1)") {
				t.Errorf("SendReceive(idempotent=%v) text = %q, want suffix %q", idempotent, err.Error(), "exists (exit code 1)")
			}
		}
	})

	t.Run("scenario: zfs send and receive/Runner without pipelines", func(t *testing.T) {
		r := &runOnly{}
		err := New(r, Options{}).SendReceive(ctx, "tank/a@s", nil, "tank/b", nil)
		if !errors.Is(err, errors.ErrUnsupported) {
			t.Errorf("SendReceive() error = %v, want ErrUnsupported", err)
		}
		if r.calls != 0 {
			t.Errorf("Run calls = %d, want 0", r.calls)
		}
	})

	t.Run("scenario: Shared interface/Both implement API", func(t *testing.T) {
		var _ API = New(command.NewFake(t), Options{})
	})
}
