// Package nodetest is an in-memory node host for tests of internal/node: a mount table plus
// real directories and files under a root. It runs no programs and needs no root.
//
// [Host] implements [node.Mounter] and [node.Filesystem]. csi-sanity and stateful flow tests use
// it; tests that check exact argv keep using the real mounter over command.Fake.
//
// Tarn test helper; no upstream counterpart.
package nodetest
