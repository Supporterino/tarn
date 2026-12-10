// Package logging builds the process-wide log/slog logger, maps the upstream log levels
// (error, warn, info, verbose, debug, silly) and redacts secrets in logged CSI requests.
//
// Ported from democratic-csi (reference/democratic-csi):
//   - src/utils/logger.js
//   - bin/democratic-csi (request redaction)
//
// Status: levels and handlers implemented (request 01); request redaction lands with request 02.
package logging
