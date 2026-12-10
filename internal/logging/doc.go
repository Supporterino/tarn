// Package logging builds the process-wide log/slog logger, maps the upstream log levels
// (error, warn, info, verbose, debug, silly) and redacts secrets in logged CSI requests.
//
// Ported from democratic-csi (reference/democratic-csi):
//   - src/utils/logger.js
//   - bin/democratic-csi (request redaction)
//
// Status: not yet implemented; see docs/roadmap.md for the request that fills it in.
package logging
