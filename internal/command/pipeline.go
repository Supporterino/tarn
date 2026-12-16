package command

import (
	"context"
	"errors"
	"time"
)

// Pipeline runs From with its stdout connected to To's stdin (`from | to`), without a shell
// (ADR 0006, ADR 0019).
//
// It replaces upstream src/utils/zfs.js send_receive, which ran
// /bin/sh -c '<sudo> zfs send … | <sudo> zfs receive …'.
type Pipeline struct {
	// From is the producing stage. Its Stdin is allowed.
	From Cmd
	// To is the consuming stage. Its Stdin must be nil: it reads From's stdout.
	To Cmd
	// Timeout bounds the whole pipeline with the Cmd.Timeout rule: >0 bound, 0 runner
	// default, <0 none. The stages' own Timeout fields are ignored.
	Timeout time.Duration
}

// Validate reports a pipeline no runner may execute. The returned error is a plain error,
// never an [*ExitError].
//
// It rejects a non-nil To.Stdin, a non-empty Dir in either stage (so a remote command line
// can never become `cd … && a | b`) and a NUL byte in either stage.
func (p Pipeline) Validate() error {
	if p.To.Stdin != nil {
		return errors.New("command: pipeline: To.Stdin must be nil, it reads From's stdout")
	}
	if p.From.Dir != "" || p.To.Dir != "" {
		return errors.New("command: pipeline: Dir is not supported in either stage")
	}
	if hasNUL(p.From) {
		return errors.New("command: pipeline: From contains a NUL byte")
	}
	if hasNUL(p.To) {
		return errors.New("command: pipeline: To contains a NUL byte")
	}
	return nil
}

// PipeRunner runs a two-stage [Pipeline] and waits for it. It is the pipe counterpart of
// [Runner], for what upstream src/utils/zfs.js send_receive did through a shell.
// Implementations must be safe for concurrent use.
type PipeRunner interface {
	RunPipeline(ctx context.Context, p Pipeline) (Result, error)
}
