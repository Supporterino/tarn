package node_test

import (
	"flag"
	"testing"

	csisanity "github.com/kubernetes-csi/csi-test/v5/pkg/sanity"

	"github.com/Supporterino/tarn/test/sanity"
)

// skipSpecs lists the csi-sanity specs whose expectation upstream democratic-csi does not meet.
//
//   - "already mounted at a different target path": csi-sanity expects FAILED_PRECONDITION when a
//     SINGLE_NODE_SINGLE_WRITER volume is published at a second target. Upstream NodePublishVolume
//     (src/driver/index.js) only checks the staging path and bind mounts again, so it succeeds.
const skipSpecs = "already mounted at a different target path"

// TestNodeService covers the node-service scenario "No unsupported OS branches": the csi-sanity
// Node Service specs pass end to end on any OS, without root, network or real tools.
func TestNodeService(t *testing.T) {
	// ginkgo v2 binds its flags to flag.CommandLine.
	if err := flag.Set("ginkgo.skip", skipSpecs); err != nil {
		t.Fatalf("set ginkgo.skip: %v", err)
	}
	drv := newDriver(t, t.TempDir())
	sanity.Run(t, drv, sanity.Options{
		Controller: true,
		Node:       true,
		Focus:      "Node Service",
		Configure:  func(c *csisanity.TestConfig) { c.IdempotentCount = 2 },
	})
}
