package kube

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"github.com/google/go-cmp/cmp"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	coordinationv1 "k8s.io/api/coordination/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/Supporterino/tarn/internal/oplock"
)

const (
	testNS      = "csi"
	testCSIName = "org.democratic-csi.nfs"
)

var leasesGR = schema.GroupResource{Group: "coordination.k8s.io", Resource: "leases"}

// newStampingClientset returns a fake clientset whose create and update reactors stamp a UID
// (on create) and an increasing resourceVersion, which the fake tracker does not assign.
func newStampingClientset() *fake.Clientset {
	cs := fake.NewClientset()
	var n atomic.Int64
	cs.PrependReactor("create", "leases", func(a k8stesting.Action) (bool, runtime.Object, error) {
		if l, ok := a.(k8stesting.CreateAction).GetObject().(*coordinationv1.Lease); ok {
			l.UID = types.UID(fmt.Sprintf("uid-%d", n.Add(1)))
			l.ResourceVersion = fmt.Sprint(n.Add(1))
		}
		return false, nil, nil
	})
	cs.PrependReactor("update", "leases", func(a k8stesting.Action) (bool, runtime.Object, error) {
		if l, ok := a.(k8stesting.UpdateAction).GetObject().(*coordinationv1.Lease); ok {
			l.ResourceVersion = fmt.Sprint(n.Add(1))
		}
		return false, nil, nil
	})
	return cs
}

func testOptions(holder string) Options {
	return Options{
		Namespace:     testNS,
		CSIName:       testCSIName,
		Holder:        holder,
		LeaseDuration: 60 * time.Second,
		RenewInterval: 15 * time.Second,
		MaxClockSkew:  10 * time.Second,
	}
}

func newTestLocker(t *testing.T, cs *fake.Clientset, holder string) *Locker {
	t.Helper()
	l, err := New(cs, testOptions(holder))
	if err != nil {
		t.Fatalf("New(%q) error = %v", holder, err)
	}
	return l
}

func leaseFor(ctx context.Context, t *testing.T, cs *fake.Clientset, key string) (*coordinationv1.Lease, error) {
	t.Helper()
	return cs.CoordinationV1().Leases(testNS).Get(ctx, LeaseName(testCSIName, key), metav1.GetOptions{})
}

func holderOf(ctx context.Context, t *testing.T, cs *fake.Clientset, key string) string {
	t.Helper()
	l, err := leaseFor(ctx, t, cs, key)
	if err != nil {
		t.Fatalf("get lease for key %q: %v", key, err)
	}
	return *l.Spec.HolderIdentity
}

// putLease stores the Lease for key "a" held by holder with the given renewTime and duration.
func putLease(ctx context.Context, t *testing.T, cs *fake.Clientset, holder string, renew time.Time, transitions int32) {
	t.Helper()
	micro := metav1.NewMicroTime(renew)
	_, err := cs.CoordinationV1().Leases(testNS).Create(ctx, &coordinationv1.Lease{
		ObjectMeta: metav1.ObjectMeta{Name: LeaseName(testCSIName, "a"), Namespace: testNS},
		Spec: coordinationv1.LeaseSpec{
			HolderIdentity:       &holder,
			LeaseDurationSeconds: new(int32(60)),
			AcquireTime:          &micro,
			RenewTime:            &micro,
			LeaseTransitions:     &transitions,
		},
	}, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("create lease: %v", err)
	}
}

// setRenewTime writes a new renewTime on the Lease for key, as its holder renewing would.
func setRenewTime(ctx context.Context, t *testing.T, cs *fake.Clientset, key string, renew time.Time) {
	t.Helper()
	l, err := leaseFor(ctx, t, cs, key)
	if err != nil {
		t.Fatalf("get lease for key %q: %v", key, err)
	}
	micro := metav1.NewMicroTime(renew)
	l.Spec.RenewTime = &micro
	if _, err := cs.CoordinationV1().Leases(testNS).Update(ctx, l, metav1.UpdateOptions{}); err != nil {
		t.Fatalf("update lease for key %q: %v", key, err)
	}
}

// leaseActions returns the recorded actions on leases, optionally only for one verb.
func leaseActions(cs *fake.Clientset, verb string) []k8stesting.Action {
	var out []k8stesting.Action
	for _, a := range cs.Actions() {
		if a.GetResource().Resource == "leases" && (verb == "" || a.GetVerb() == verb) {
			out = append(out, a)
		}
	}
	return out
}

// TestNew covers scenarios "Valid options" and "Missing namespace" (bin/democratic-csi operationLock).
func TestNew(t *testing.T) {
	valid := testOptions("ctrl-0_u1")
	tests := []struct {
		name    string
		mutate  func(*Options)
		wantErr bool
	}{
		{"valid options", func(*Options) {}, false},
		{"missing namespace", func(o *Options) { o.Namespace = "" }, true},
		{"missing csi name", func(o *Options) { o.CSIName = "" }, true},
		{"missing holder", func(o *Options) { o.Holder = "" }, true},
		{"zero lease duration", func(o *Options) { o.LeaseDuration = 0 }, true},
		{"negative renew interval", func(o *Options) { o.RenewInterval = -time.Second }, true},
		{"negative clock skew", func(o *Options) { o.MaxClockSkew = -time.Second }, true},
		{"zero clock skew", func(o *Options) { o.MaxClockSkew = 0 }, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			opts := valid
			tc.mutate(&opts)
			l, err := New(fake.NewClientset(), opts)
			if (err != nil) != tc.wantErr {
				t.Fatalf("New(%+v) error = %v, wantErr %v", opts, err, tc.wantErr)
			}
			if (l == nil) != tc.wantErr {
				t.Errorf("New(%+v) locker = %v, want nil %v", opts, l, tc.wantErr)
			}
			if l != nil {
				var _ oplock.Locker = l
			}
		})
	}
}

// TestTryLockCreatesLease covers scenarios "Created Lease" and "Free key".
func TestTryLockCreatesLease(t *testing.T) {
	ctx := context.Background()
	cs := newStampingClientset()
	l := newTestLocker(t, cs, "ctrl-0_u1")
	before := time.Now()
	release, err := l.TryLock(context.Background(), "volume_id_v1")
	if err != nil {
		t.Fatalf("TryLock error = %v", err)
	}
	defer release()

	if got := len(leaseActions(cs, "create")); got != 1 {
		t.Errorf("create actions on leases = %d, want 1", got)
	}
	lease, err := leaseFor(ctx, t, cs, "volume_id_v1")
	if err != nil {
		t.Fatalf("lease not found: %v", err)
	}
	wantLabels := map[string]string{"app.kubernetes.io/managed-by": "tarn", "app.kubernetes.io/component": "lock"}
	if d := cmp.Diff(wantLabels, lease.Labels); d != "" {
		t.Errorf("labels (-want +got):\n%s", d)
	}
	wantAnn := map[string]string{"tarn/lock-key": "volume_id_v1", "tarn/csi-name": testCSIName}
	if d := cmp.Diff(wantAnn, lease.Annotations); d != "" {
		t.Errorf("annotations (-want +got):\n%s", d)
	}
	s := lease.Spec
	if s.HolderIdentity == nil || *s.HolderIdentity != "ctrl-0_u1" {
		t.Errorf("holderIdentity = %v, want ctrl-0_u1", s.HolderIdentity)
	}
	if s.LeaseDurationSeconds == nil || *s.LeaseDurationSeconds != 60 {
		t.Errorf("leaseDurationSeconds = %v, want 60", s.LeaseDurationSeconds)
	}
	if s.AcquireTime == nil || s.RenewTime == nil || !s.AcquireTime.Equal(s.RenewTime) || s.AcquireTime.Time.Before(before.Add(-time.Second)) {
		t.Errorf("acquireTime = %v, renewTime = %v, want equal and now", s.AcquireTime, s.RenewTime)
	}
	if lease.UID == "" || lease.ResourceVersion == "" {
		t.Errorf("stamped uid %q resourceVersion %q, want both set (test helper)", lease.UID, lease.ResourceVersion)
	}
}

// TestTryLockHeldInSameProcess covers scenario "Held in the same process": no API call.
func TestTryLockHeldInSameProcess(t *testing.T) {
	cs := newStampingClientset()
	l := newTestLocker(t, cs, "ctrl-0_u1")
	release, err := l.TryLock(context.Background(), "a")
	if err != nil {
		t.Fatalf("TryLock(a) error = %v", err)
	}
	defer release()
	cs.ClearActions()

	_, err = l.TryLock(context.Background(), "a")
	if !errors.Is(err, oplock.ErrLocked) {
		t.Errorf("TryLock(a) again error = %v, want ErrLocked", err)
	}
	if got := leaseActions(cs, ""); len(got) != 0 {
		t.Errorf("API actions = %v, want none", got)
	}
}

// TestTryLockContendedAcrossReplicas covers scenario "Two replicas share a clientset".
func TestTryLockContendedAcrossReplicas(t *testing.T) {
	ctx := context.Background()
	cs := newStampingClientset()
	l1, l2 := newTestLocker(t, cs, "p1_u1"), newTestLocker(t, cs, "p2_u2")
	release, err := l1.TryLock(context.Background(), "volume_id_v1")
	if err != nil {
		t.Fatalf("L1 TryLock error = %v", err)
	}
	defer release()

	_, err = l2.TryLock(context.Background(), "volume_id_v1")
	if !errors.Is(err, oplock.ErrLocked) {
		t.Fatalf("L2 TryLock error = %v, want ErrLocked", err)
	}
	if !strings.Contains(err.Error(), "volume_id_v1") {
		t.Errorf("error %q does not name the key volume_id_v1", err)
	}
	if got := holderOf(ctx, t, cs, "volume_id_v1"); got != "p1_u1" {
		t.Errorf("holder = %q, want p1_u1", got)
	}
}

// TestAbortedThroughInterceptor covers scenario "ABORTED through the interceptor", mapping the
// error as internal/server lockInterceptor does.
func TestAbortedThroughInterceptor(t *testing.T) {
	cs := newStampingClientset()
	l1, l2 := newTestLocker(t, cs, "p1_u1"), newTestLocker(t, cs, "p2_u2")
	release, err := l1.TryLock(context.Background(), "volume_id_v1")
	if err != nil {
		t.Fatalf("L1 TryLock error = %v", err)
	}
	defer release()

	keys := oplock.KeysFor("DeleteVolume", &csi.DeleteVolumeRequest{VolumeId: "v1"})
	_, err = l2.TryLock(context.Background(), keys...)
	if !errors.Is(err, oplock.ErrLocked) {
		t.Fatalf("L2 TryLock(%v) error = %v, want ErrLocked", keys, err)
	}
	err = oplock.AbortedError(keys)
	if got := status.Code(err); got != codes.Aborted {
		t.Errorf("code = %v, want Aborted", got)
	}
	const want = `operation locked due to in progress operation(s): ["volume_id_v1"]`
	if got := status.Convert(err).Message(); got != want {
		t.Errorf("message = %q, want %q", got, want)
	}
}

// TestTakeover covers "Crashed holder", "Within clock skew" (expiry on first sight),
// "Transitions counted" and "Takeover conflict".
func TestTakeover(t *testing.T) {
	ctx := context.Background()
	t.Run("crashed holder", func(t *testing.T) {
		cs := newStampingClientset()
		putLease(ctx, t, cs, "dead_u0", time.Now().Add(-71*time.Second), 0)
		l := newTestLocker(t, cs, "p2_u2")
		release, err := l.TryLock(ctx, "a")
		if err != nil {
			t.Fatalf("TryLock error = %v, want takeover", err)
		}
		defer release()
		if got := holderOf(ctx, t, cs, "a"); got != "p2_u2" {
			t.Errorf("holder = %q, want p2_u2", got)
		}
	})
	t.Run("within clock skew", func(t *testing.T) {
		cs := newStampingClientset()
		putLease(ctx, t, cs, "p1_u1", time.Now().Add(-65*time.Second), 0)
		_, err := newTestLocker(t, cs, "p2_u2").TryLock(ctx, "a")
		if !errors.Is(err, oplock.ErrLocked) {
			t.Errorf("TryLock error = %v, want ErrLocked", err)
		}
	})
	t.Run("transitions counted", func(t *testing.T) {
		cs := newStampingClientset()
		putLease(ctx, t, cs, "dead_u0", time.Now().Add(-2*time.Minute), 2)
		release, err := newTestLocker(t, cs, "p2_u2").TryLock(ctx, "a")
		if err != nil {
			t.Fatalf("TryLock error = %v", err)
		}
		defer release()
		lease, err := leaseFor(ctx, t, cs, "a")
		if err != nil {
			t.Fatal(err)
		}
		if got := lease.Spec.LeaseTransitions; got == nil || *got != 3 {
			t.Errorf("leaseTransitions = %v, want 3", got)
		}
		if got := *lease.Spec.HolderIdentity; got != "p2_u2" {
			t.Errorf("holder = %q, want p2_u2", got)
		}
		if lease.Annotations["tarn/lock-key"] != "a" {
			t.Errorf("annotations = %v, want tarn/lock-key a", lease.Annotations)
		}
	})
	t.Run("takeover conflict", func(t *testing.T) {
		cs := newStampingClientset()
		putLease(ctx, t, cs, "dead_u0", time.Now().Add(-2*time.Minute), 0)
		var rv atomic.Value
		cs.PrependReactor("update", "leases", func(a k8stesting.Action) (bool, runtime.Object, error) {
			rv.Store(a.(k8stesting.UpdateAction).GetObject().(*coordinationv1.Lease).ResourceVersion)
			return true, nil, apierrors.NewConflict(leasesGR, "a", errors.New("changed"))
		})
		l := newTestLocker(t, cs, "p2_u2")
		_, err := l.TryLock(ctx, "a")
		if !errors.Is(err, oplock.ErrLocked) {
			t.Fatalf("TryLock error = %v, want ErrLocked", err)
		}
		stored, getErr := leaseFor(ctx, t, cs, "a")
		if getErr != nil {
			t.Fatal(getErr)
		}
		if got := rv.Load(); got != stored.ResourceVersion {
			t.Errorf("update carried resourceVersion %v, want the one read, %q", got, stored.ResourceVersion)
		}
		if n := len(l.held); n != 0 {
			t.Errorf("locker holds %d keys, want none", n)
		}
	})
}

// TestTakeoverNotFoundRetries covers "NotFound on update or read MUST retry the create, at most
// 3 attempts in all, then count as held".
func TestTakeoverNotFoundRetries(t *testing.T) {
	cs := newStampingClientset()
	cs.PrependReactor("create", "leases", func(a k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewAlreadyExists(leasesGR, "a")
	})
	cs.PrependReactor("get", "leases", func(a k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewNotFound(leasesGR, "a")
	})
	_, err := newTestLocker(t, cs, "p1_u1").TryLock(context.Background(), "a")
	if !errors.Is(err, oplock.ErrLocked) {
		t.Fatalf("TryLock error = %v, want ErrLocked", err)
	}
	if got := len(leaseActions(cs, "create")); got != 3 {
		t.Errorf("create attempts = %d, want 3", got)
	}
}

// TestExpiryByObservation covers "Stale after local observation", "Renewed holder is not expired"
// and "Holder clock far behind but renewing".
func TestExpiryByObservation(t *testing.T) {
	ctx := context.Background()
	t.Run("stale after local observation", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			cs := newStampingClientset()
			putLease(ctx, t, cs, "p1_u1", time.Now(), 0)
			l2 := newTestLocker(t, cs, "p2_u2")
			if _, err := l2.TryLock(ctx, "a"); !errors.Is(err, oplock.ErrLocked) {
				t.Fatalf("first TryLock error = %v, want ErrLocked", err)
			}
			time.Sleep(61 * time.Second)
			release, err := l2.TryLock(ctx, "a")
			if err != nil {
				t.Fatalf("TryLock after 61s error = %v, want success", err)
			}
			defer release()
			if got := holderOf(ctx, t, cs, "a"); got != "p2_u2" {
				t.Errorf("holder = %q, want p2_u2", got)
			}
		})
	})
	t.Run("renewed holder is not expired", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			cs := newStampingClientset()
			putLease(ctx, t, cs, "p1_u1", time.Now(), 0)
			l2 := newTestLocker(t, cs, "p2_u2")
			if _, err := l2.TryLock(ctx, "a"); !errors.Is(err, oplock.ErrLocked) {
				t.Fatalf("first TryLock error = %v, want ErrLocked", err)
			}
			time.Sleep(30 * time.Second)
			setRenewTime(ctx, t, cs, "a", time.Now())
			time.Sleep(31 * time.Second)
			if _, err := l2.TryLock(ctx, "a"); !errors.Is(err, oplock.ErrLocked) {
				t.Errorf("TryLock at 61s error = %v, want ErrLocked", err)
			}
		})
	})
	// Reading the spec literally, a first look at a 5-minute-old renewTime is "first sight" and
	// expired. So L first looks while renewTime is fresh, which creates its observation entry;
	// every later change restarts the observation and is never judged by the wall clock.
	t.Run("holder clock far behind but renewing", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			cs := newStampingClientset()
			putLease(ctx, t, cs, "p1_u1", time.Now(), 0)
			l := newTestLocker(t, cs, "p2_u2")
			if _, err := l.TryLock(ctx, "a"); !errors.Is(err, oplock.ErrLocked) {
				t.Fatalf("first TryLock error = %v, want ErrLocked", err)
			}
			for elapsed := 5; elapsed <= 600; elapsed += 5 {
				time.Sleep(5 * time.Second)
				if elapsed%15 == 0 {
					setRenewTime(ctx, t, cs, "a", time.Now().Add(-5*time.Minute))
				}
				if elapsed%10 == 0 {
					if _, err := l.TryLock(ctx, "a"); !errors.Is(err, oplock.ErrLocked) {
						t.Fatalf("TryLock at %ds error = %v, want ErrLocked", elapsed, err)
					}
				}
			}
		})
	})
}

// TestTryLockAllOrNothing covers "Second key held", "API error rolls back", "Cancelled context",
// plus duplicate and empty key lists.
func TestTryLockAllOrNothing(t *testing.T) {
	ctx := context.Background()
	t.Run("second key held", func(t *testing.T) {
		cs := newStampingClientset()
		other := newTestLocker(t, cs, "p1_u1")
		release, err := other.TryLock(ctx, "b")
		if err != nil {
			t.Fatal(err)
		}
		defer release()

		_, err = newTestLocker(t, cs, "p2_u2").TryLock(ctx, "b", "a")
		if !errors.Is(err, oplock.ErrLocked) || !strings.Contains(err.Error(), `"b"`) {
			t.Fatalf("TryLock(b, a) error = %v, want ErrLocked naming b", err)
		}
		if _, err := leaseFor(ctx, t, cs, "a"); !apierrors.IsNotFound(err) {
			t.Errorf("lease for a: error = %v, want NotFound", err)
		}
	})
	t.Run("api error rolls back", func(t *testing.T) {
		cs := newStampingClientset()
		nameB := LeaseName(testCSIName, "b")
		cs.PrependReactor("create", "leases", func(a k8stesting.Action) (bool, runtime.Object, error) {
			if a.(k8stesting.CreateAction).GetObject().(*coordinationv1.Lease).Name == nameB {
				return true, nil, apierrors.NewInternalError(errors.New("boom"))
			}
			return false, nil, nil
		})
		_, err := newTestLocker(t, cs, "p1_u1").TryLock(ctx, "a", "b")
		if err == nil || errors.Is(err, oplock.ErrLocked) {
			t.Fatalf("TryLock(a, b) error = %v, want an API error", err)
		}
		if !apierrors.IsInternalError(err) {
			t.Errorf("TryLock(a, b) error = %v, want InternalError in the chain", err)
		}
		if !strings.Contains(err.Error(), `"b"`) {
			t.Errorf("error %q does not name key b", err)
		}
		if _, err := leaseFor(ctx, t, cs, "a"); !apierrors.IsNotFound(err) {
			t.Errorf("lease for a: error = %v, want NotFound", err)
		}
	})
	t.Run("cancelled context", func(t *testing.T) {
		cs := newStampingClientset()
		cctx, cancel := context.WithCancel(ctx)
		cancel()
		_, err := newTestLocker(t, cs, "p1_u1").TryLock(cctx, "a")
		if !errors.Is(err, context.Canceled) {
			t.Errorf("TryLock error = %v, want context.Canceled", err)
		}
		if got := leaseActions(cs, ""); len(got) != 0 {
			t.Errorf("API actions = %v, want none", got)
		}
	})
	t.Run("duplicates and no keys", func(t *testing.T) {
		cs := newStampingClientset()
		l := newTestLocker(t, cs, "p1_u1")
		release, err := l.TryLock(ctx, "a", "a")
		if err != nil {
			t.Fatalf("TryLock(a, a) error = %v", err)
		}
		release()
		release, err = l.TryLock(ctx)
		if err != nil {
			t.Fatalf("TryLock() error = %v", err)
		}
		release()
		if got := len(leaseActions(cs, "create")); got != 1 {
			t.Errorf("create actions = %d, want 1", got)
		}
	})
}

// TestTryLockConcurrentSameLocker checks that two goroutines on one Locker cannot both take a key.
func TestTryLockConcurrentSameLocker(t *testing.T) {
	cs := newStampingClientset()
	l := newTestLocker(t, cs, "p1_u1")
	t.Cleanup(l.Close) // stops the renewal of the key the winner holds
	var wg sync.WaitGroup
	var won atomic.Int32
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := l.TryLock(context.Background(), "a"); err == nil {
				won.Add(1)
			}
		}()
	}
	wg.Wait()
	if got := won.Load(); got != 1 {
		t.Errorf("goroutines that took key a = %d, want 1", got)
	}
}

// TestLockWaits covers "Waits for release" and "Context ends".
func TestLockWaits(t *testing.T) {
	ctx := context.Background()
	t.Run("waits for release", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			cs := newStampingClientset()
			l1, l2 := newTestLocker(t, cs, "p1_u1"), newTestLocker(t, cs, "p2_u2")
			release1, err := l1.TryLock(context.Background(), "a")
			if err != nil {
				t.Fatal(err)
			}
			start := time.Now()
			var got time.Duration
			var lockErr error
			done := make(chan struct{})
			go func() {
				defer close(done)
				var release func()
				release, lockErr = l2.Lock(context.Background(), "a")
				got = time.Since(start)
				if release != nil {
					release()
				}
			}()
			time.Sleep(3 * time.Second)
			release1()
			<-done
			if lockErr != nil {
				t.Fatalf("Lock error = %v", lockErr)
			}
			if got < 3*time.Second || got > 8*time.Second {
				t.Errorf("Lock returned after %v, want between 3s and 8s", got)
			}
		})
	})
	t.Run("context ends", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			cs := newStampingClientset()
			l1, l2 := newTestLocker(t, cs, "p1_u1"), newTestLocker(t, cs, "p2_u2")
			release1, err := l1.TryLock(ctx, "a")
			if err != nil {
				t.Fatal(err)
			}
			defer release1()
			lctx, cancel := context.WithTimeout(ctx, 2*time.Second)
			defer cancel()
			release, err := l2.Lock(lctx, "a")
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("Lock error = %v, want DeadlineExceeded", err)
			}
			if release != nil {
				t.Error("Lock returned a release func with an error")
			}
			if got := holderOf(ctx, t, cs, "a"); got != "p1_u1" {
				t.Errorf("holder = %q, want p1_u1", got)
			}
			if n := len(l2.held); n != 0 {
				t.Errorf("L2 holds %d keys, want none", n)
			}
		})
	})
	t.Run("api errors are retried", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			cs := newStampingClientset()
			var calls atomic.Int32
			cs.PrependReactor("create", "leases", func(a k8stesting.Action) (bool, runtime.Object, error) {
				if calls.Add(1) == 1 {
					return true, nil, apierrors.NewInternalError(errors.New("boom"))
				}
				return false, nil, nil
			})
			release, err := newTestLocker(t, cs, "p1_u1").Lock(context.Background(), "a")
			if err != nil {
				t.Fatalf("Lock error = %v", err)
			}
			release()
			if got := calls.Load(); got != 2 {
				t.Errorf("create calls = %d, want 2", got)
			}
		})
	})
}

// TestRelease covers "Release frees the key" and "Stale resourceVersion is harmless".
func TestRelease(t *testing.T) {
	ctx := context.Background()
	t.Run("release frees the key", func(t *testing.T) {
		cs := newStampingClientset()
		l1, l2 := newTestLocker(t, cs, "p1_u1"), newTestLocker(t, cs, "p2_u2")
		release, err := l1.TryLock(ctx, "a")
		if err != nil {
			t.Fatal(err)
		}
		lease, err := leaseFor(ctx, t, cs, "a")
		if err != nil {
			t.Fatal(err)
		}
		release()

		deletes := leaseActions(cs, "delete")
		if len(deletes) != 1 {
			t.Fatalf("delete actions = %d, want 1", len(deletes))
		}
		pre := deletes[0].(k8stesting.DeleteActionImpl).DeleteOptions.Preconditions
		if pre == nil || pre.UID == nil || *pre.UID != lease.UID || pre.ResourceVersion == nil || *pre.ResourceVersion != lease.ResourceVersion {
			t.Errorf("delete preconditions = %+v, want uid %q resourceVersion %q", pre, lease.UID, lease.ResourceVersion)
		}
		release2, err := l2.TryLock(ctx, "a")
		if err != nil {
			t.Fatalf("L2 TryLock after release error = %v", err)
		}
		release2()
	})
	t.Run("stale resourceVersion is harmless", func(t *testing.T) {
		cs := newStampingClientset()
		var buf bytes.Buffer
		opts := testOptions("p1_u1")
		opts.Logger = slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
		l, err := New(cs, opts)
		if err != nil {
			t.Fatal(err)
		}
		release, err := l.TryLock(ctx, "a")
		if err != nil {
			t.Fatal(err)
		}
		cs.PrependReactor("delete", "leases", func(a k8stesting.Action) (bool, runtime.Object, error) {
			return true, nil, apierrors.NewConflict(leasesGR, "a", errors.New("stale"))
		})
		release()
		if s := buf.String(); strings.Contains(s, `"WARN"`) || strings.Contains(s, `"ERROR"`) {
			t.Errorf("log has warn or error records:\n%s", s)
		}
		cs.ClearActions()
		release()
		if got := leaseActions(cs, ""); len(got) != 0 {
			t.Errorf("second release made API actions %v, want none", got)
		}
		if n := len(l.held); n != 0 {
			t.Errorf("locker holds %d keys after release, want none", n)
		}
	})
	t.Run("other delete errors are logged at warn", func(t *testing.T) {
		cs := newStampingClientset()
		var buf bytes.Buffer
		opts := testOptions("p1_u1")
		opts.Logger = slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
		l, err := New(cs, opts)
		if err != nil {
			t.Fatal(err)
		}
		release, err := l.TryLock(ctx, "a")
		if err != nil {
			t.Fatal(err)
		}
		cs.PrependReactor("delete", "leases", func(a k8stesting.Action) (bool, runtime.Object, error) {
			return true, nil, apierrors.NewInternalError(errors.New("boom"))
		})
		release()
		if s := buf.String(); !strings.Contains(s, `"WARN"`) || !strings.Contains(s, `"key":"a"`) {
			t.Errorf("log = %q, want a warn record naming key a", s)
		}
	})
	t.Run("release after the request context was cancelled", func(t *testing.T) {
		cs := newStampingClientset()
		cctx, cancel := context.WithCancel(ctx)
		release, err := newTestLocker(t, cs, "p1_u1").TryLock(cctx, "a")
		if err != nil {
			t.Fatal(err)
		}
		cancel()
		release()
		if _, err := leaseFor(ctx, t, cs, "a"); !apierrors.IsNotFound(err) {
			t.Errorf("lease for a after release: error = %v, want NotFound", err)
		}
	})
}
