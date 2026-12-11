// Package kube is the kubernetes operation lock backend: each held key is a
// coordination.k8s.io/v1 Lease in the controller's namespace, so concurrent CSI calls on the
// same volume or snapshot fail fast with codes.Aborted across controller replicas (ADR 0016).
//
// Ported from democratic-csi (reference/democratic-csi):
//   - bin/democratic-csi (operationLock, and the TODO above it about replicas > 1)
//
// Status: implemented in request 27.
package kube
