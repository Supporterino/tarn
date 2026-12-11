// Package locking reads the Tarn-only tarn.controller.locking settings and selects the
// operation lock backend at start-up (ADR 0016).
//
// Ported from democratic-csi (reference/democratic-csi):
//   - bin/democratic-csi (operationLock)
//
// Status: implemented in request 27.
package locking
