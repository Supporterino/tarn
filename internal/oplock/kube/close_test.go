package kube

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"go.uber.org/goleak"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	k8stesting "k8s.io/client-go/testing"

	"github.com/Supporterino/tarn/internal/oplock"
)

func metav1DeleteOptions() metav1.DeleteOptions { return metav1.DeleteOptions{} }
func metav1UpdateOptions() metav1.UpdateOptions { return metav1.UpdateOptions{} }

// TestCloseNoLeakedGoroutines covers "No leaked goroutines".
func TestCloseNoLeakedGoroutines(t *testing.T) {
	ctx := context.Background()
	cs := newStampingClientset()
	l := newTestLocker(t, cs, "p1_u1")
	var releases []func()
	for _, k := range []string{"a", "b", "c"} {
		release, err := l.TryLock(ctx, k)
		if err != nil {
			t.Fatal(err)
		}
		releases = append(releases, release)
	}
	releases[0]()
	l.Close()
	l.Close()
	goleak.VerifyNone(t)
	list, err := cs.CoordinationV1().Leases(testNS).List(ctx, metav1.ListOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 0 {
		t.Errorf("leases after Close = %d, want 0", len(list.Items))
	}
	releases[1]() // a release func after Close is a no-op
}

// TestUseAfterClose covers "Use after close".
func TestUseAfterClose(t *testing.T) {
	ctx := context.Background()
	cs := newStampingClientset()
	l := newTestLocker(t, cs, "p1_u1")
	l.Close()
	cs.ClearActions()
	if _, err := l.TryLock(ctx, "a"); err == nil || errors.Is(err, oplock.ErrLocked) {
		t.Errorf("TryLock after Close error = %v, want non-nil and not ErrLocked", err)
	}
	if _, err := l.Lock(ctx, "a"); err == nil || errors.Is(err, oplock.ErrLocked) {
		t.Errorf("Lock after Close error = %v, want non-nil and not ErrLocked", err)
	}
	if got := cs.Actions(); len(got) != 0 {
		t.Errorf("API actions after Close = %v, want none", got)
	}
}

// TestCloseDuringAcquire checks that a Lease created while Close runs is given back.
func TestCloseDuringAcquire(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := context.Background()
		cs := newStampingClientset()
		started, proceed := make(chan struct{}), make(chan struct{})
		cs.PrependReactor("create", "leases", func(k8stesting.Action) (bool, runtime.Object, error) {
			close(started)
			<-proceed
			return false, nil, nil
		})
		l := newTestLocker(t, cs, "p1_u1")
		errc := make(chan error, 1)
		go func() {
			_, err := l.TryLock(ctx, "a")
			errc <- err
		}()
		<-started
		closed := make(chan struct{})
		go func() {
			l.Close()
			close(closed)
		}()
		synctest.Wait() // Close is now waiting for the acquisition
		close(proceed)
		<-closed
		if err := <-errc; err == nil || errors.Is(err, oplock.ErrLocked) {
			t.Errorf("TryLock racing Close error = %v, want non-nil and not ErrLocked", err)
		}
		list, err := cs.CoordinationV1().Leases(testNS).List(ctx, metav1.ListOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if len(list.Items) != 0 {
			t.Errorf("leases after Close = %d, want 0", len(list.Items))
		}
	})
}
