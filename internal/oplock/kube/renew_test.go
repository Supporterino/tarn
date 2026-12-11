package kube

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/Supporterino/tarn/internal/oplock"
)

// syncBuffer is a log sink that the renewal goroutine and the test may touch concurrently.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

// lostRecords returns the "operation lock lease lost" records logged so far.
func (b *syncBuffer) lostRecords(t *testing.T) []map[string]any {
	t.Helper()
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []map[string]any
	dec := json.NewDecoder(bytes.NewReader(b.buf.Bytes()))
	for dec.More() {
		var rec map[string]any
		if err := dec.Decode(&rec); err != nil {
			t.Fatalf("decode log record: %v", err)
		}
		if rec["msg"] == "operation lock lease lost" {
			out = append(out, rec)
		}
	}
	return out
}

func newLoggingLocker(t *testing.T, cs *fake.Clientset) (*Locker, *syncBuffer) {
	t.Helper()
	buf := new(syncBuffer)
	opts := testOptions("p1_u1")
	opts.Logger = slog.New(slog.NewJSONHandler(buf, nil))
	l, err := New(cs, opts)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return l, buf
}

// countUpdates prepends a reactor that counts lease updates and lets them fall through.
func countUpdates(cs *fake.Clientset) *atomic.Int32 {
	var n atomic.Int32
	cs.PrependReactor("update", "leases", func(k8stesting.Action) (bool, runtime.Object, error) {
		n.Add(1)
		return false, nil, nil
	})
	return &n
}

func checkOneLost(t *testing.T, buf *syncBuffer, wantReason string) {
	t.Helper()
	recs := buf.lostRecords(t)
	if len(recs) != 1 {
		t.Fatalf("operation lock lease lost records = %d (%v), want 1", len(recs), recs)
	}
	rec := recs[0]
	if rec["level"] != "ERROR" || rec["key"] != "a" || rec["lease"] != LeaseName(testCSIName, "a") {
		t.Errorf("lost record = %v, want level ERROR, key a, lease %s", rec, LeaseName(testCSIName, "a"))
	}
	if reason, _ := rec["reason"].(string); wantReason != "" && reason != wantReason {
		t.Errorf("lost record reason = %q, want %q", reason, wantReason)
	}
}

// TestRenewalWhileHeld covers "Long operation keeps its Lease".
func TestRenewalWhileHeld(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := context.Background()
		cs := newStampingClientset()
		updates := countUpdates(cs)
		l1, buf := newLoggingLocker(t, cs)
		l2 := newTestLocker(t, cs, "p2_u2")
		defer l2.Close()
		release, err := l1.TryLock(ctx, "a")
		if err != nil {
			t.Fatal(err)
		}
		first, err := leaseFor(ctx, t, cs, "a")
		if err != nil {
			t.Fatal(err)
		}
		for range 30 {
			time.Sleep(10 * time.Second)
			if _, err := l2.TryLock(ctx, "a"); !errors.Is(err, oplock.ErrLocked) {
				t.Fatalf("L2 TryLock error = %v, want ErrLocked", err)
			}
		}
		if got := updates.Load(); got < 19 {
			t.Errorf("renewal updates after 5 minutes = %d, want at least 19", got)
		}
		last, err := leaseFor(ctx, t, cs, "a")
		if err != nil {
			t.Fatal(err)
		}
		if !last.Spec.RenewTime.After(first.Spec.RenewTime.Time) {
			t.Errorf("renewTime = %v, want after %v", last.Spec.RenewTime, first.Spec.RenewTime)
		}
		release()
		if recs := buf.lostRecords(t); len(recs) != 0 {
			t.Errorf("lost records = %v, want none", recs)
		}
	})
}

// TestRenewalTransientError covers "Transient renewal error".
func TestRenewalTransientError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := context.Background()
		cs := newStampingClientset()
		var calls atomic.Int32
		cs.PrependReactor("update", "leases", func(k8stesting.Action) (bool, runtime.Object, error) {
			if calls.Add(1) == 1 {
				return true, nil, apierrors.NewInternalError(errors.New("boom"))
			}
			return false, nil, nil
		})
		l, buf := newLoggingLocker(t, cs)
		release, err := l.TryLock(ctx, "a")
		if err != nil {
			t.Fatal(err)
		}
		first, err := leaseFor(ctx, t, cs, "a")
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(20 * time.Second) // tick at 15 s fails, the retry follows 1-2 s later
		synctest.Wait()
		if got := calls.Load(); got != 2 {
			t.Errorf("update calls = %d, want 2", got)
		}
		cur, err := leaseFor(ctx, t, cs, "a")
		if err != nil {
			t.Fatal(err)
		}
		if !cur.Spec.RenewTime.After(first.Spec.RenewTime.Time) {
			t.Errorf("renewTime = %v, want after %v", cur.Spec.RenewTime, first.Spec.RenewTime)
		}
		release()
		if recs := buf.lostRecords(t); len(recs) != 0 {
			t.Errorf("lost records = %v, want none", recs)
		}
	})
}

// TestRenewalLeaseDeleted covers "Lease deleted behind our back".
func TestRenewalLeaseDeleted(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := context.Background()
		cs := newStampingClientset()
		l, buf := newLoggingLocker(t, cs)
		release, err := l.TryLock(ctx, "a")
		if err != nil {
			t.Fatal(err)
		}
		if err := cs.CoordinationV1().Leases(testNS).Delete(ctx, LeaseName(testCSIName, "a"), metav1DeleteOptions()); err != nil {
			t.Fatal(err)
		}
		time.Sleep(20 * time.Second)
		synctest.Wait()
		checkOneLost(t, buf, "lease deleted")

		time.Sleep(2 * time.Minute) // renewal stopped: still one record
		synctest.Wait()
		checkOneLost(t, buf, "")
		if _, err := l.TryLock(ctx, "a"); !errors.Is(err, oplock.ErrLocked) {
			t.Errorf("TryLock of a lost key error = %v, want ErrLocked (still held until release)", err)
		}
		release()
		if got := len(l.held); got != 0 {
			t.Errorf("held keys after release = %d, want 0", got)
		}
	})
}

// TestRenewalKeepsFailing covers "Renewals keep failing".
func TestRenewalKeepsFailing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := context.Background()
		cs := newStampingClientset()
		cs.PrependReactor("update", "leases", func(k8stesting.Action) (bool, runtime.Object, error) {
			return true, nil, apierrors.NewInternalError(errors.New("boom"))
		})
		l, buf := newLoggingLocker(t, cs)
		release, err := l.TryLock(ctx, "a")
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(3 * time.Minute)
		synctest.Wait()
		checkOneLost(t, buf, "")
		release()
	})
}

// TestRenewalConflict covers the Conflict path: re-read and retry while the Lease is still ours,
// lost once someone else holds it.
func TestRenewalConflict(t *testing.T) {
	// conflictOnce installs a reactor that fails the next update after arm is set; it must run
	// before the Locker starts renewing.
	conflictOnce := func(cs *fake.Clientset) (arm *atomic.Bool) {
		arm = new(atomic.Bool)
		cs.PrependReactor("update", "leases", func(k8stesting.Action) (bool, runtime.Object, error) {
			if arm.CompareAndSwap(true, false) {
				return true, nil, apierrors.NewConflict(leasesGR, "a", errors.New("stale"))
			}
			return false, nil, nil
		})
		return arm
	}
	t.Run("still ours", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			cs := newStampingClientset()
			conflictOnce(cs).Store(true)
			l, buf := newLoggingLocker(t, cs)
			release, err := l.TryLock(context.Background(), "a")
			if err != nil {
				t.Fatal(err)
			}
			time.Sleep(20 * time.Second)
			synctest.Wait()
			if recs := buf.lostRecords(t); len(recs) != 0 {
				t.Errorf("lost records = %v, want none", recs)
			}
			if got := len(leaseActions(cs, "update")); got != 2 {
				t.Errorf("update actions = %d, want 2 (conflict, then retry)", got)
			}
			release()
		})
	})
	t.Run("held by someone else", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx := context.Background()
			cs := newStampingClientset()
			arm := conflictOnce(cs)
			l, buf := newLoggingLocker(t, cs)
			release, err := l.TryLock(ctx, "a")
			if err != nil {
				t.Fatal(err)
			}
			lease, err := leaseFor(ctx, t, cs, "a")
			if err != nil {
				t.Fatal(err)
			}
			lease.Spec.HolderIdentity = new("p2_u2")
			if _, err := cs.CoordinationV1().Leases(testNS).Update(ctx, lease, metav1UpdateOptions()); err != nil {
				t.Fatal(err)
			}
			arm.Store(true)
			time.Sleep(20 * time.Second)
			synctest.Wait()
			checkOneLost(t, buf, "held by p2_u2")
			release()
		})
	})
}

// TestReleaseStopsRenewal covers "release stops the renewal goroutine" and the delete using the
// resourceVersion the renewal last wrote.
func TestReleaseStopsRenewal(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := context.Background()
		cs := newStampingClientset()
		updates := countUpdates(cs)
		l, _ := newLoggingLocker(t, cs)
		release, err := l.TryLock(ctx, "a")
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(20 * time.Second)
		synctest.Wait()
		renewed, err := leaseFor(ctx, t, cs, "a")
		if err != nil {
			t.Fatal(err)
		}
		release()
		deletes := leaseActions(cs, "delete")
		if len(deletes) != 1 {
			t.Fatalf("delete actions = %d, want 1", len(deletes))
		}
		pre := deletes[0].(k8stesting.DeleteActionImpl).DeleteOptions.Preconditions
		if pre == nil || pre.ResourceVersion == nil || *pre.ResourceVersion != renewed.ResourceVersion || *pre.UID != renewed.UID {
			t.Errorf("delete preconditions = %+v, want uid %q resourceVersion %q", pre, renewed.UID, renewed.ResourceVersion)
		}
		before := updates.Load()
		time.Sleep(time.Minute)
		if got := updates.Load(); got != before {
			t.Errorf("updates after release = %d, want %d", got, before)
		}
	})
}
