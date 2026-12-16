package sshexec

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/Supporterino/tarn/internal/command"
)

// errOpenSession and errStartCommand mark the two failures [Client.Run] treats specially: a
// session that could not be opened (redial once) and a command that may have started
// (never re-sent). They are matched with errors.Is, so the message text is free to change.
var (
	errOpenSession  = errors.New("sshexec: open session")
	errStartCommand = errors.New("sshexec: start command")
)

// validateCmd rejects a command that cannot be sent as a POSIX shell line: a NUL byte in any
// part, or an Env entry that is not NAME=value. sshd's AcceptEnv would refuse ssh "env"
// requests, so the environment travels as an env(1) prefix and must be well formed.
func validateCmd(c command.Cmd) error {
	if strings.ContainsRune(c.Name, 0) || strings.ContainsRune(c.Dir, 0) {
		return errors.New("sshexec: argument contains a NUL byte")
	}
	for _, s := range [][]string{c.Args, c.Env} {
		for _, v := range s {
			if strings.ContainsRune(v, 0) {
				return errors.New("sshexec: argument contains a NUL byte")
			}
		}
	}
	for _, e := range c.Env {
		if !validEnv(e) {
			return errors.New("sshexec: invalid environment entry, want NAME=value with NAME matching [A-Za-z_][A-Za-z0-9_]*")
		}
	}
	return nil
}

// validEnv reports whether e is NAME=value with a portable NAME.
func validEnv(e string) bool {
	name, _, ok := strings.Cut(e, "=")
	if !ok || name == "" {
		return false
	}
	for i, r := range name {
		switch {
		case r == '_', r >= 'A' && r <= 'Z', r >= 'a' && r <= 'z':
		case r >= '0' && r <= '9' && i > 0:
		default:
			return false
		}
	}
	return true
}

// remoteLine builds the command line sent to the remote shell: sudo -n, then env K=V..., then
// the program, all through [QuoteCommand], with "cd <dir> && " in front when c.Dir is set. The
// caller has run validateCmd.
//
// Replaces src/utils/zfs_ssh_exec_client.js buildCommand, which joined argv unescaped.
func remoteLine(sudoPath string, c command.Cmd) string {
	var argv []string
	if c.Sudo {
		if sudoPath == "" {
			sudoPath = "sudo"
		}
		argv = append(argv, sudoPath, "-n")
	}
	if len(c.Env) > 0 {
		argv = append(argv, "env")
		argv = append(argv, c.Env...)
	}
	argv = append(argv, c.Name)
	argv = append(argv, c.Args...)
	line := QuoteCommand(argv)
	if c.Dir != "" {
		line = QuoteCommand([]string{"cd", c.Dir}) + " && " + line
	}
	return line
}

// runSession runs line in a new exec session on conn and waits for it. Cancellation of ctx
// (including its timeout cause) kills the remote command with SIGKILL and returns an
// [*command.ExitError]. The connection stays usable unless the server does not acknowledge the
// kill within killGrace; then abandon is called to drop it.
//
// Ported from src/utils/zfs_ssh_exec_client.js _rexec / _nexec.
func runSession(ctx context.Context, conn *ssh.Client, c command.Cmd, line string, killGrace time.Duration, abandon func()) (command.Result, error) {
	fail := command.Result{ExitCode: -1}
	sess, err := conn.NewSession()
	if err != nil {
		return fail, fmt.Errorf("%w: %w", errOpenSession, err)
	}
	defer func() { _ = sess.Close() }() // already closed after a kill; the error carries no information

	var stdout, stderr bytes.Buffer
	sess.Stdout, sess.Stderr = &stdout, &stderr
	var stdin io.WriteCloser
	if c.Stdin != nil {
		// Our own copier instead of sess.Stdin: Wait waits for x/crypto's copier, which blocks
		// forever on a reader that never ends when the remote command exits without reading it.
		if stdin, err = sess.StdinPipe(); err != nil {
			return fail, fmt.Errorf("sshexec: open stdin: %w", err)
		}
	}
	if err := sess.Start(line); err != nil {
		return fail, fmt.Errorf("%w: %w", errStartCommand, err)
	}
	if stdin != nil {
		// shortcut: a Read blocked on c.Stdin cannot be interrupted, so this goroutine lives
		// until the reader returns; upgrade if callers pass readers that never end.
		go func() {
			_, _ = io.Copy(stdin, c.Stdin) // errors mean the command ended or was killed
			_ = stdin.Close()              // sends EOF
		}()
	}

	// Wait runs in a goroutine we can race against ctx.
	done := make(chan error, 1)
	go func() { done <- sess.Wait() }()

	select {
	case err = <-done:
		return mapWaitResult(command.Result{Stdout: stdout.Bytes(), Stderr: stderr.Bytes()}, err)
	case <-ctx.Done():
	}
	_ = sess.Signal(ssh.SIGKILL) // best effort: servers may ignore it, Close ends the channel anyway
	_ = sess.Close()
	// Wait returns only when the peer answers or the connection ends, so a silent dead host
	// would block here for minutes. After the grace period the connection is dropped, which
	// ends Wait; the next Run redials.
	grace := time.NewTimer(killGrace)
	defer grace.Stop()
	select {
	case <-done: //nolint:errcheck // the exit error of the kill carries nothing new
	case <-grace.C:
		abandon()
		<-done //nolint:errcheck // same
	}
	// The copiers have finished once Wait returned, so the buffers are safe to read; its error
	// is an exit error of the kill that carries nothing new.
	res := command.Result{Stdout: stdout.Bytes(), Stderr: stderr.Bytes(), ExitCode: -1}
	if errors.Is(context.Cause(ctx), command.ErrTimeout) {
		return res, &command.ExitError{Result: res, TimedOut: true, Err: command.ErrTimeout}
	}
	return res, &command.ExitError{Result: res, Err: ctx.Err()}
}

// mapWaitResult turns the error of ssh.Session.Wait into the Runner contract: nil for exit
// status 0, an [*command.ExitError] for a non-zero status or a signal (exit code -1), and a
// plain error when the connection ended before the remote exit status arrived.
func mapWaitResult(res command.Result, err error) (command.Result, error) {
	if err == nil {
		return res, nil
	}
	var exitErr *ssh.ExitError
	if errors.As(err, &exitErr) {
		res.ExitCode = exitErr.ExitStatus()
		if exitErr.Signal() != "" { // x/crypto reports 128+ for a signal; upstream's code is -1
			res.ExitCode = -1
		}
		return res, &command.ExitError{Result: res}
	}
	res.ExitCode = -1
	return res, fmt.Errorf("sshexec: connection lost during command: %w", err)
}
