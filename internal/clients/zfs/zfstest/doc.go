// Package zfstest is an in-memory model of ZFS for tests: it will implement zfs.API, so drivers
// and the csi-sanity suites run against it instead of command.Fake scripts.
//
// It runs no commands, starts no goroutines and is safe for concurrent use. Failures are
// *zfs.Error values whose text is OpenZFS 2.2's (lib/libzfs/libzfs_dataset.c, libzfs_util.c) and
// whose Kind comes from zfs.Classify, so callers branch on them exactly as on real output.
//
// Not simulated: compression, real data, `written`, bookmarks, holds, encryption and
// receive -F.
package zfstest
