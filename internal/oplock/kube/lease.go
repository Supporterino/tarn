package kube

import (
	"crypto/sha256"
	"encoding/hex"
	"math"
	"time"

	coordinationv1 "k8s.io/api/coordination/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// Labels and annotations on every Lease this package writes.
const (
	labelManagedBy    = "app.kubernetes.io/managed-by"
	labelComponent    = "app.kubernetes.io/component"
	annotationKey     = "tarn/lock-key"
	annotationCSIName = "tarn/csi-name"
)

// LeaseName returns the name of the Lease that holds key for the CSI driver csiName:
// "tarn-lock-" plus the first 20 hex characters of sha256(csiName + "\x00" + key).
func LeaseName(csiName, key string) string {
	sum := sha256.Sum256([]byte(csiName + "\x00" + key))
	return "tarn-lock-" + hex.EncodeToString(sum[:])[:20]
}

// leaseSeconds returns d as whole seconds for leaseDurationSeconds, rounded up, at least 1.
func leaseSeconds(d time.Duration) int32 {
	s := math.Ceil(d.Seconds())
	return int32(min(max(s, 1), math.MaxInt32))
}

// newLease returns the Lease that records this locker holding key, as a new object.
func (l *Locker) newLease(key, name string, now time.Time) *coordinationv1.Lease {
	lease := &coordinationv1.Lease{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: l.opts.Namespace}}
	l.fill(lease, key, now)
	lease.Spec.LeaseTransitions = new(int32(0))
	return lease
}

// takeover returns a copy of cur, an expired Lease, with this locker as the holder. The copy
// keeps cur's resourceVersion, so the Update fails if anyone changed the Lease since the read.
func (l *Locker) takeover(cur *coordinationv1.Lease, key string, now time.Time) *coordinationv1.Lease {
	lease := cur.DeepCopy()
	transitions := int32(0)
	if t := cur.Spec.LeaseTransitions; t != nil {
		transitions = *t
	}
	l.fill(lease, key, now)
	lease.Spec.LeaseTransitions = new(transitions + 1)
	return lease
}

// fill sets the labels, annotations and holder fields every held Lease carries.
func (l *Locker) fill(lease *coordinationv1.Lease, key string, now time.Time) {
	if lease.Labels == nil {
		lease.Labels = make(map[string]string, 2)
	}
	lease.Labels[labelManagedBy] = "tarn"
	lease.Labels[labelComponent] = "lock"
	if lease.Annotations == nil {
		lease.Annotations = make(map[string]string, 2)
	}
	lease.Annotations[annotationKey] = key
	lease.Annotations[annotationCSIName] = l.opts.CSIName
	micro := metav1.NewMicroTime(now)
	lease.Spec.HolderIdentity = new(l.opts.Holder)
	lease.Spec.LeaseDurationSeconds = new(leaseSeconds(l.opts.LeaseDuration))
	lease.Spec.AcquireTime = &micro
	lease.Spec.RenewTime = &micro
}
