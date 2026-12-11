package kube

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// lostError marks a renewal that found the Lease gone or taken over by someone else.
type lostError struct{ reason string }

func (e lostError) Error() string { return e.reason }

// renew keeps h's Lease alive until ctx is done: every RenewInterval it sets renewTime to now.
// A transient failure is retried after a 1-2 s jittered backoff. When the Lease is gone or
// someone else holds it, or no renewal has succeeded for LeaseDuration, it logs once and stops;
// the operation itself is never interrupted and the key stays held until release.
func (l *Locker) renew(ctx context.Context, h *held) {
	defer close(h.done)
	ticker := time.NewTicker(l.opts.RenewInterval)
	defer ticker.Stop()
	lastOK := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		for {
			err := l.renewOnce(ctx, h)
			if err == nil {
				lastOK = time.Now()
				break
			}
			if ctx.Err() != nil {
				return
			}
			reason := ""
			if lost, ok := errors.AsType[lostError](err); ok {
				reason = lost.reason
			} else if since := time.Since(lastOK); since >= l.opts.LeaseDuration {
				reason = fmt.Sprintf("renewal failed for %s: %v", since.Round(time.Second), err)
			}
			if reason != "" {
				l.log.Error("operation lock lease lost", "key", h.key, "lease", h.name, "reason", reason)
				return
			}
			backoff := time.NewTimer(time.Second + rand.N(time.Second)) //nolint:gosec // G404: backoff jitter, not security
			select {
			case <-backoff.C:
			case <-ctx.Done():
				backoff.Stop()
				return
			}
		}
	}
}

// renewOnce updates h's Lease once, adopting the fresh resourceVersion after a Conflict as long
// as the Lease is still ours. It returns an [lostError] when it is not.
func (l *Locker) renewOnce(ctx context.Context, h *held) error {
	leases := l.cs.CoordinationV1().Leases(l.opts.Namespace)
	l.mu.Lock()
	cur := h.lease
	l.mu.Unlock()
	for range maxAttempts {
		next := cur.DeepCopy()
		micro := metav1.NewMicroTime(time.Now())
		next.Spec.RenewTime = &micro
		updated, err := leases.Update(ctx, next, metav1.UpdateOptions{})
		switch {
		case err == nil:
			l.mu.Lock()
			h.lease = updated
			l.mu.Unlock()
			return nil
		case apierrors.IsNotFound(err):
			return lostError{"lease deleted"}
		case !apierrors.IsConflict(err):
			return err
		}
		fresh, err := leases.Get(ctx, h.name, metav1.GetOptions{})
		switch {
		case apierrors.IsNotFound(err):
			return lostError{"lease deleted"}
		case err != nil:
			return err
		case fresh.UID != cur.UID:
			return lostError{"lease replaced"}
		case fresh.Spec.HolderIdentity == nil || *fresh.Spec.HolderIdentity != l.opts.Holder:
			holder := ""
			if fresh.Spec.HolderIdentity != nil {
				holder = *fresh.Spec.HolderIdentity
			}
			return lostError{"held by " + holder}
		}
		cur = fresh
		l.mu.Lock()
		h.lease = fresh
		l.mu.Unlock()
	}
	return errors.New("renewal conflicted repeatedly")
}
