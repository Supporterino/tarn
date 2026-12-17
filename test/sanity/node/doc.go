// Package node is the csi-sanity Node Service suite against a test hostpath driver served over
// nodetest (internal/node/nodetest, an in-memory mount table), so it needs no root, network or
// real tools and passes on macOS.
//
// Upstream ran csi-sanity in CI against real appliances with the configs in ci/configs
// (reference/democratic-csi); this suite is the end-to-end check of the Node RPCs of
// internal/node with the file attachers.
package node
