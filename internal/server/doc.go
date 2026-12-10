// Package server runs the gRPC endpoint on TCP and/or a unix socket, installs the interceptors
// (logging, panic recovery, error mapping, operation locks) and shuts down gracefully on
// signals.
//
// Ported from democratic-csi (reference/democratic-csi):
//   - bin/democratic-csi (getServer, requestHandlerProxy, shutdown)
//
// Status: implemented (request 02): [Run] serves TCP and unix listeners with the interceptor
// chain and shuts down gracefully; [ShutdownSignals] lists the signals the caller should watch.
package server
