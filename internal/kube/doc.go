// Package kube is the small Kubernetes API surface the driver needs: finding a
// PersistentVolume by CSI volume handle and reading PersistentVolumeClaims.
//
// Ported from democratic-csi (reference/democratic-csi):
//   - src/driver/index.js (getDerivedVolumeContext, getPersistentVolumeClaim)
//   - bin/k8s-csi-cleaner
//
// Status: implemented in request 03 (lazy client, FindPVByVolumeHandle, GetPVC);
// the k8s-csi-cleaner use comes later.
package kube
