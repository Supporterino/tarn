package kube

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	coordinationv1 "k8s.io/api/coordination/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/Supporterino/tarn/internal/oplock"
)

const (
	// maxAttempts bounds the create/read/update cycle for one key when Leases vanish under it.
	maxAttempts = 3
	// releaseTimeout bounds the Lease delete on release, whatever the caller's context did.
	releaseTimeout = 10 * time.Second
	// backoffStart and backoffMax bound the wait between attempts of [Locker.Lock].
	backoffStart = 250 * time.Millisecond
	backoffMax   = 5 * time.Second
)

// Options configures a [Locker].
type Options struct {
	// Namespace holds the Leases (the controller's own namespace).
	Namespace string
	// CSIName is the CSI driver name; it separates the Leases of different drivers.
	CSIName string
	// Holder identifies this process in holderIdentity; it must be unique per process.
	Holder string
	// LeaseDuration is how long a Lease counts as held without being renewed.
	LeaseDuration time.Duration
	// RenewInterval is how often a held Lease is renewed.
	RenewInterval time.Duration
	// MaxClockSkew widens the wall-clock judgement of a Lease seen for the first time.
	MaxClockSkew time.Duration
	// Logger receives warnings; nil discards them.
	Logger *slog.Logger
}

// held is one key this Locker holds or is acquiring.
type held struct {
	key, name string
	lease     *coordinationv1.Lease // last known Lease; guarded by Locker.mu
	cancel    context.CancelFunc    // stops the renewal goroutine; nil when none runs
	done      chan struct{}         // closed when the renewal goroutine has exited
	once      sync.Once
}

// Locker is the Lease-backed [oplock.Locker]. It is safe for concurrent use.
//
// Ported from bin/democratic-csi operationLock.
type Locker struct {
	cs   kubernetes.Interface
	opts Options
	log  *slog.Logger
	obs  observations

	mu       sync.Mutex
	held     map[string]*held // by key
	closed   bool
	inflight sync.WaitGroup // acquisitions that have reserved a key but not finished
}

// errClosed is returned by TryLock and Lock after [Locker.Close]; it is not [oplock.ErrLocked].
var errClosed = errors.New("operation lock: kubernetes locker is closed")

var _ oplock.Locker = (*Locker)(nil)

// New returns a Locker that stores its Leases through cs.
func New(cs kubernetes.Interface, opts Options) (*Locker, error) {
	switch {
	case opts.Namespace == "":
		return nil, errors.New("lease locker: namespace is required")
	case opts.CSIName == "":
		return nil, errors.New("lease locker: csi name is required")
	case opts.Holder == "":
		return nil, errors.New("lease locker: holder is required")
	case opts.LeaseDuration <= 0:
		return nil, errors.New("lease locker: lease duration must be positive")
	case opts.RenewInterval <= 0:
		return nil, errors.New("lease locker: renew interval must be positive")
	case opts.MaxClockSkew < 0:
		return nil, errors.New("lease locker: max clock skew must not be negative")
	}
	log := opts.Logger
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Locker{cs: cs, opts: opts, log: log, held: make(map[string]*held)}, nil
}

// TryLock implements [oplock.Locker]: every key or none. A key held by this process is reported
// held without an API call; a key held elsewhere is [oplock.ErrLocked] naming the key; any other
// API failure is returned wrapped with the key and Lease name.
func (l *Locker) TryLock(ctx context.Context, keys ...string) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	keys = slices.Compact(slices.Sorted(slices.Values(keys)))
	taken := make([]*held, 0, len(keys))
	for _, k := range keys {
		h, err := l.acquire(ctx, k)
		if err != nil {
			for _, t := range taken {
				l.release(ctx, t)
			}
			return nil, err
		}
		taken = append(taken, h)
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			for _, h := range taken {
				l.release(ctx, h)
			}
		})
	}, nil
}

// Lock implements [oplock.Locker]: it retries while key is held (or the API fails) with a
// jittered backoff from 250 ms doubling to 5 s, until ctx is done.
func (l *Locker) Lock(ctx context.Context, key string) (func(), error) {
	backoff := backoffStart
	for {
		release, err := l.TryLock(ctx, key)
		if err == nil {
			return release, nil
		}
		if errors.Is(err, errClosed) {
			return nil, err
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, fmt.Errorf("lock %q: %w", key, ctxErr)
		}
		wait := min(time.Duration(float64(backoff)*(0.8+0.4*rand.Float64())), backoffMax) //nolint:gosec // G404: backoff jitter, not security
		timer := time.NewTimer(wait)
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
			return nil, fmt.Errorf("lock %q: %w", key, ctx.Err())
		}
		backoff = min(backoff*2, backoffMax)
	}
}

// acquire takes one key: it reserves it in memory, then in the cluster, and undoes the
// reservation on failure.
func (l *Locker) acquire(ctx context.Context, key string) (*held, error) {
	h := &held{key: key, name: LeaseName(l.opts.CSIName, key)}
	l.mu.Lock()
	if l.closed {
		l.mu.Unlock()
		return nil, errClosed
	}
	if _, ok := l.held[key]; ok {
		l.mu.Unlock()
		return nil, errHeld(key)
	}
	l.held[key] = h
	l.inflight.Add(1)
	l.mu.Unlock()
	defer l.inflight.Done()

	lease, err := l.acquireLease(ctx, h)
	l.mu.Lock()
	if err != nil {
		delete(l.held, key)
		l.mu.Unlock()
		return nil, err
	}
	h.lease = lease
	if l.closed {
		// Close ran while we were acquiring: give the Lease back instead of renewing it.
		l.mu.Unlock()
		l.release(ctx, h)
		return nil, errClosed
	}
	// The renewal outlives the request: it must not depend on ctx.
	rctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	h.cancel, h.done = cancel, make(chan struct{})
	l.mu.Unlock()
	go l.renew(rctx, h)
	return h, nil
}

// Close releases every key still held, waits for the renewal goroutines to exit and makes
// later TryLock and Lock calls fail with an error that is not [oplock.ErrLocked]. It is safe to
// call more than once.
func (l *Locker) Close() {
	l.mu.Lock()
	l.closed = true
	var live []*held
	for _, h := range l.held {
		if h.lease != nil {
			live = append(live, h)
		}
	}
	l.mu.Unlock()
	for _, h := range live {
		l.release(context.Background(), h)
	}
	l.inflight.Wait()
}

func errHeld(key string) error {
	return fmt.Errorf("%w: key %q is held", oplock.ErrLocked, key)
}

// acquireLease creates the Lease for h, or takes over an expired one.
func (l *Locker) acquireLease(ctx context.Context, h *held) (*coordinationv1.Lease, error) {
	leases := l.cs.CoordinationV1().Leases(l.opts.Namespace)
	wrap := func(op string, err error) error {
		return fmt.Errorf("operation lock key %q (lease %s): %s: %w", h.key, h.name, op, err)
	}
	for range maxAttempts {
		created, err := leases.Create(ctx, l.newLease(h.key, h.name, time.Now()), metav1.CreateOptions{})
		if err == nil {
			l.obs.forget(h.name)
			return created, nil
		}
		if !apierrors.IsAlreadyExists(err) {
			return nil, wrap("create", err)
		}

		cur, err := leases.Get(ctx, h.name, metav1.GetOptions{})
		if apierrors.IsNotFound(err) {
			l.obs.forget(h.name)
			continue
		}
		if err != nil {
			return nil, wrap("get", err)
		}
		if !l.obs.expired(h.name, cur, time.Now(), l.opts.LeaseDuration, l.opts.MaxClockSkew) {
			return nil, errHeld(h.key)
		}

		updated, err := leases.Update(ctx, l.takeover(cur, h.key, time.Now()), metav1.UpdateOptions{})
		switch {
		case err == nil:
			l.obs.forget(h.name)
			return updated, nil
		case apierrors.IsConflict(err):
			return nil, errHeld(h.key)
		case apierrors.IsNotFound(err):
			l.obs.forget(h.name)
		default:
			return nil, wrap("update", err)
		}
	}
	return nil, errHeld(h.key)
}

// release stops h's renewal, deletes its Lease, guarded by its UID and last known resourceVersion, and frees the
// key. ctx supplies values only: the delete runs under its own timeout so a cancelled request
// still frees its keys. It is idempotent; a failed delete is logged and the Lease expires on its
// own.
func (l *Locker) release(ctx context.Context, h *held) {
	h.once.Do(func() {
		if h.cancel != nil {
			h.cancel()
			<-h.done
		}
		l.mu.Lock()
		lease := h.lease
		l.mu.Unlock()

		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), releaseTimeout)
		defer cancel()
		var opts metav1.DeleteOptions
		if lease != nil {
			opts.Preconditions = &metav1.Preconditions{UID: &lease.UID, ResourceVersion: &lease.ResourceVersion}
		}
		err := l.cs.CoordinationV1().Leases(l.opts.Namespace).Delete(ctx, h.name, opts)
		if err != nil && !apierrors.IsNotFound(err) && !apierrors.IsConflict(err) {
			l.log.Warn("releasing operation lock failed; the lease will expire", "key", h.key, "lease", h.name, "error", err)
		}

		l.mu.Lock()
		defer l.mu.Unlock()
		if l.held[h.key] == h {
			delete(l.held, h.key)
		}
	})
}
