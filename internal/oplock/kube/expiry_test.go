package kube

import (
	"testing"
	"time"

	coordinationv1 "k8s.io/api/coordination/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func testLease(holder string, renew, acquire *time.Time, seconds *int32) *coordinationv1.Lease {
	l := &coordinationv1.Lease{Spec: coordinationv1.LeaseSpec{HolderIdentity: &holder, LeaseDurationSeconds: seconds}}
	if renew != nil {
		l.Spec.RenewTime = new(metav1.NewMicroTime(*renew))
	}
	if acquire != nil {
		l.Spec.AcquireTime = new(metav1.NewMicroTime(*acquire))
	}
	return l
}

// TestObservationsFirstSight covers the scenario "Expiry on first sight".
func TestObservationsFirstSight(t *testing.T) {
	now := time.Now()
	ago := func(d time.Duration) *time.Time { return new(now.Add(-d)) }
	tests := []struct {
		name  string
		lease *coordinationv1.Lease
		want  bool
	}{
		{"renewTime older than duration plus skew", testLease("h", ago(71*time.Second), nil, new(int32(60))), true},
		{"exactly duration plus skew", testLease("h", ago(70*time.Second), nil, new(int32(60))), false},
		{"within clock skew", testLease("h", ago(65*time.Second), nil, new(int32(60))), false},
		{"acquireTime used without renewTime", testLease("h", nil, ago(71*time.Second), new(int32(60))), true},
		{"renewTime wins over acquireTime", testLease("h", ago(time.Second), ago(time.Hour), new(int32(60))), false},
		{"neither time", testLease("h", nil, nil, new(int32(60))), false},
		{"default duration when unset", testLease("h", ago(71*time.Second), nil, nil), true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var o observations
			if got := o.expired("n", tc.lease, now, 60*time.Second, 10*time.Second); got != tc.want {
				t.Errorf("expired() = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestObservationsLocalClock covers "Expiry judged by local observation": unchanged values for
// the duration expire; a change of holder or renewTime restarts the observation.
func TestObservationsLocalClock(t *testing.T) {
	start := time.Now()
	dur := 60 * time.Second
	l := testLease("h1", &start, nil, new(int32(60)))

	var o observations
	if o.expired("n", l, start, dur, 0) {
		t.Fatal("expired() on first sight of a fresh Lease = true, want false")
	}
	if o.expired("n", l, start.Add(59*time.Second), dur, 0) {
		t.Error("expired() after 59s unchanged = true, want false")
	}
	if !o.expired("n", l, start.Add(60*time.Second), dur, 0) {
		t.Error("expired() after 60s unchanged = false, want true")
	}

	renewed := testLease("h1", new(start.Add(30*time.Second)), nil, new(int32(60)))
	if o.expired("n", renewed, start.Add(61*time.Second), dur, 0) {
		t.Error("expired() after renewTime changed = true, want false (restart)")
	}
	if o.expired("n", renewed, start.Add(120*time.Second), dur, 0) {
		t.Error("expired() 59s after the restart = true, want false")
	}
	other := testLease("h2", new(start.Add(30*time.Second)), nil, new(int32(60)))
	if o.expired("n", other, start.Add(121*time.Second), dur, 0) {
		t.Error("expired() after holder changed = true, want false (restart)")
	}
	if !o.expired("n", other, start.Add(181*time.Second), dur, 0) {
		t.Error("expired() 60s after the holder change = false, want true")
	}
}

func TestObservationsForgetAndPrune(t *testing.T) {
	start := time.Now()
	l := testLease("h", &start, nil, new(int32(60)))

	var o observations
	o.expired("n", l, start, time.Minute, 0)
	o.forget("n")
	if len(o.m) != 0 {
		t.Errorf("entries after forget = %d, want 0", len(o.m))
	}

	// An entry not looked at for more than twice the duration is dropped, so a Lease seen again
	// later is judged as first sight (here: fresh, so not expired despite 3 minutes passing).
	o.expired("n", l, start, time.Minute, 0)
	later := start.Add(3 * time.Minute)
	if o.expired("n", testLease("h", &later, nil, new(int32(60))), later, time.Minute, 0) {
		t.Error("expired() after prune = true, want false")
	}
	// An entry looked at regularly is kept even when its observation is old.
	var p observations
	p.expired("n", l, start, time.Minute, 0)
	for i := 1; i <= 5; i++ {
		p.expired("n", l, start.Add(time.Duration(i)*90*time.Second), time.Minute, 0)
	}
	if !p.expired("n", l, start.Add(8*time.Minute), time.Minute, 0) {
		t.Error("expired() on a watched, unchanged Lease = false, want true")
	}
}
