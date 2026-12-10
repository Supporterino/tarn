// Package kube is the small Kubernetes API surface the driver needs: finding a
// PersistentVolume by CSI volume handle and reading PersistentVolumeClaims.
//
// Ported from democratic-csi (reference/democratic-csi):
//   - src/driver/index.js (getDerivedVolumeContext, getPersistentVolumeClaim)
//   - bin/k8s-csi-cleaner
//
// Status: not yet implemented; see docs/roadmap.md for the request that fills it in.
package kube
