package kube

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	coordinationv1 "k8s.io/api/coordination/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	k8stesting "k8s.io/client-go/testing"

	"github.com/Supporterino/tarn/internal/oplock"
)

// TestTakeoverNotFoundOnUpdate covers "NotFound on update ... MUST retry the create, at most 3
// attempts in all, then count as held" (Takeover with optimistic update): the Lease vanishes
// between the read and the update, and the create is retried.
func TestTakeoverNotFoundOnUpdate(t *testing.T) {
	ctx := context.Background()
	leasesGVR := coordinationv1.SchemeGroupVersion.WithResource("leases")

	t.Run("vanished Lease is created on retry", func(t *testing.T) {
		cs := newStampingClientset()
		putLease(ctx, t, cs, "dead_u0", time.Now().Add(-2*time.Minute), 0)
		cs.ClearActions() // drop the seeding create
		var once bool
		cs.PrependReactor("update", "leases", func(a k8stesting.Action) (bool, runtime.Object, error) {
			if once {
				return false, nil, nil
			}
			once = true
			if err := cs.Tracker().Delete(leasesGVR, testNS, LeaseName(testCSIName, "a")); err != nil {
				t.Errorf("delete lease behind the locker's back: %v", err)
			}
			return true, nil, apierrors.NewNotFound(leasesGR, "a")
		})
		l := newTestLocker(t, cs, "p2_u2")
		release, err := l.TryLock(ctx, "a")
		if err != nil {
			t.Fatalf("TryLock error = %v, want success after the retried create", err)
		}
		defer release()
		if got := len(leaseActions(cs, "create")); got != 2 {
			t.Errorf("create actions = %d, want 2 (the retry included)", got)
		}
		if got := holderOf(ctx, t, cs, "a"); got != "p2_u2" {
			t.Errorf("holder = %q, want p2_u2", got)
		}
	})

	t.Run("always NotFound counts as held after 3 attempts", func(t *testing.T) {
		cs := newStampingClientset()
		cs.PrependReactor("create", "leases", func(k8stesting.Action) (bool, runtime.Object, error) {
			return true, nil, apierrors.NewAlreadyExists(leasesGR, "a")
		})
		putExpired := newStampingClientset() // only to build an expired Lease object
		putLease(ctx, t, putExpired, "dead_u0", time.Now().Add(-2*time.Minute), 0)
		stale, err := putExpired.CoordinationV1().Leases(testNS).Get(ctx, LeaseName(testCSIName, "a"), metav1.GetOptions{})
		if err != nil {
			t.Fatal(err)
		}
		cs.PrependReactor("get", "leases", func(k8stesting.Action) (bool, runtime.Object, error) {
			return true, stale.DeepCopy(), nil
		})
		cs.PrependReactor("update", "leases", func(k8stesting.Action) (bool, runtime.Object, error) {
			return true, nil, apierrors.NewNotFound(leasesGR, "a")
		})
		l := newTestLocker(t, cs, "p2_u2")
		_, err = l.TryLock(ctx, "a")
		if !errors.Is(err, oplock.ErrLocked) {
			t.Fatalf("TryLock error = %v, want ErrLocked", err)
		}
		if got := len(leaseActions(cs, "create")); got != 3 {
			t.Errorf("create attempts = %d, want 3", got)
		}
		if n := len(l.held); n != 0 {
			t.Errorf("locker holds %d keys, want none", n)
		}
	})
}

// TestLockBackoffIsCapped covers "Lock waits with backoff ... never exceeds 5 s": after a long
// wait, a release is noticed within one capped sleep.
func TestLockBackoffIsCapped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cs := newStampingClientset()
		l1, l2 := newTestLocker(t, cs, "p1_u1"), newTestLocker(t, cs, "p2_u2")
		release1, err := l1.TryLock(context.Background(), "a")
		if err != nil {
			t.Fatal(err)
		}
		const held = 2 * time.Minute
		start := time.Now()
		var elapsed time.Duration
		var lockErr error
		done := make(chan struct{})
		go func() {
			defer close(done)
			var release func()
			release, lockErr = l2.Lock(context.Background(), "a")
			elapsed = time.Since(start)
			if release != nil {
				release()
			}
		}()
		time.Sleep(held)
		release1()
		<-done
		if lockErr != nil {
			t.Fatalf("Lock error = %v", lockErr)
		}
		if elapsed > held+5*time.Second {
			t.Errorf("Lock returned %v after a release at %v, want within one 5s backoff", elapsed, held)
		}
	})
}
