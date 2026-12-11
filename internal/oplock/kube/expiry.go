package kube

import (
	"sync"
	"time"

	coordinationv1 "k8s.io/api/coordination/v1"
)

// observation is what a locker last saw of one Lease and when it first saw those values.
type observation struct {
	holder     string
	renewTime  time.Time
	observedAt time.Time // when holder and renewTime were first seen unchanged
	lastLooked time.Time // when the Lease was last judged, for pruning
	duration   time.Duration
}

// observations judges Lease expiry by local observation, as client-go leader election does:
// a Lease whose holder and renewTime have not changed for its duration, measured on this
// process's monotonic clock, is expired. It is safe for concurrent use; the zero value is ready.
type observations struct {
	mu sync.Mutex
	m  map[string]observation
}

// expired reports whether l, the Lease called name, may be taken over at now. def is the duration
// to use when the Lease carries none; skew widens the wall-clock judgement on first sight.
//
// A Lease seen for the first time is expired only when its renewTime (else acquireTime) is older
// than its duration plus skew by the wall clock; with neither time it is not expired. A Lease
// whose holder or renewTime changed since the last look restarts the observation and is not
// expired.
func (o *observations) expired(name string, l *coordinationv1.Lease, now time.Time, def, skew time.Duration) bool {
	dur := def
	if s := l.Spec.LeaseDurationSeconds; s != nil && *s > 0 {
		dur = time.Duration(*s) * time.Second
	}
	var holder string
	if h := l.Spec.HolderIdentity; h != nil {
		holder = *h
	}
	var renew time.Time
	if r := l.Spec.RenewTime; r != nil {
		renew = r.Time
	}

	o.mu.Lock()
	defer o.mu.Unlock()
	if o.m == nil {
		o.m = make(map[string]observation)
	}
	// Prune by last look, so a Lease we keep watching is never dropped mid-observation.
	for n, e := range o.m {
		if now.Sub(e.lastLooked) > 2*e.duration {
			delete(o.m, n)
		}
	}

	prev, seen := o.m[name]
	cur := observation{holder: holder, renewTime: renew, observedAt: now, lastLooked: now, duration: dur}
	switch {
	case !seen:
		o.m[name] = cur
		ref := renew
		if ref.IsZero() && l.Spec.AcquireTime != nil {
			ref = l.Spec.AcquireTime.Time
		}
		return !ref.IsZero() && now.Sub(ref) > dur+skew
	case prev.holder != holder || !prev.renewTime.Equal(renew):
		o.m[name] = cur
		return false
	}
	prev.lastLooked = now
	prev.duration = dur
	o.m[name] = prev
	return now.Sub(prev.observedAt) >= dur
}

// forget drops the observation of the Lease called name.
func (o *observations) forget(name string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	delete(o.m, name)
}
