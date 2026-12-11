package oplock

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// ErrLocked is returned by [Locker.TryLock] when a key is already held.
var ErrLocked = errors.New("operation locked")

// Backend names an operation lock implementation.
type Backend string

// The operation lock backends (ADR 0016, tarn.controller.locking.backend).
const (
	// BackendAuto is a selection value only: Leases when usable, else memory.
	BackendAuto Backend = "auto"
	// BackendMemory keeps the locks in process memory, as upstream does.
	BackendMemory Backend = "memory"
	// BackendKubernetes holds locks as Leases; it is built by internal/oplock/kube.
	BackendKubernetes Backend = "kubernetes"
)

// ParseBackend returns the Backend named s: auto, memory or kubernetes (case-sensitive).
func ParseBackend(s string) (Backend, error) {
	switch b := Backend(s); b {
	case BackendAuto, BackendMemory, BackendKubernetes:
		return b, nil
	}
	return "", fmt.Errorf("invalid operation lock backend %q (choices: auto, memory, kubernetes)", s)
}

// Locker serialises operations by key. Implementations are safe for concurrent use.
type Locker interface {
	// TryLock takes every key at once or none: if any key is held it returns [ErrLocked].
	// With a cancelled ctx it returns ctx.Err(). release is idempotent.
	TryLock(ctx context.Context, keys ...string) (release func(), err error)
	// Lock waits until key is free or ctx is done, then takes it. release is idempotent.
	Lock(ctx context.Context, key string) (release func(), err error)
}

// New returns the memory Locker. The kubernetes backend imports this package, so it cannot be
// built here; internal/oplock/kube builds it.
func New(b Backend) (Locker, error) {
	switch b {
	case BackendMemory:
		return newMemory(), nil
	case BackendKubernetes:
		return nil, fmt.Errorf("operation lock backend %q needs a Kubernetes client; build it with internal/oplock/kube", string(b))
	default:
		return nil, fmt.Errorf("unknown operation lock backend %q", string(b))
	}
}

// AbortedError returns the codes.Aborted error for a call whose lock keys are in flight.
//
// Ported from bin/democratic-csi requestHandlerProxy (operationLock).
func AbortedError(keys []string) error {
	if keys == nil {
		keys = []string{}
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false) // JSON.stringify does not escape <, > or &
	if err := enc.Encode(keys); err != nil {
		// Encoding a []string cannot fail.
		return status.Error(codes.Aborted, "operation locked due to in progress operation(s)")
	}
	return status.Error(codes.Aborted,
		"operation locked due to in progress operation(s): "+string(bytes.TrimRight(buf.Bytes(), "\n")))
}
