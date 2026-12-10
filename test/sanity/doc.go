// Package sanity is the in-process csi-sanity harness: it serves a [driver.Driver] over a unix
// socket in a temp directory with the real gRPC server and runs the csi-test v5 suite against it.
//
// Upstream ran csi-sanity in CI against real appliances with the configs in ci/configs
// (reference/democratic-csi); this harness runs the same suite without root or network.
package sanity
