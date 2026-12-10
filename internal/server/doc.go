// Package server runs the gRPC endpoint on TCP and/or a unix socket, installs the interceptors
// (logging, panic recovery, error mapping, operation locks) and shuts down gracefully on
// signals.
//
// Ported from democratic-csi (reference/democratic-csi):
//   - bin/democratic-csi (getServer, requestHandlerProxy, shutdown)
//
// Status: not yet implemented; see docs/roadmap.md for the request that fills it in.
package server
