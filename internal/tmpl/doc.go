// Package tmpl renders the Handlebars templates users put in driver configs (idTemplate,
// nameTemplate, share comments, dataset properties) with upstream-compatible semantics.
//
// Rendering uses a vendored copy of raymond v2.0.48 (internal/tmpl/raymond, ADR 0008) whose
// escaping is patched to the Handlebars 4.7.8 escapeExpression table. Only this package may
// import it. A [Renderer] caches compiled templates.
//
// Ported from democratic-csi (reference/democratic-csi):
//   - handlebars usages in src/driver/*
//
// Status: implemented (request 03).
package tmpl
