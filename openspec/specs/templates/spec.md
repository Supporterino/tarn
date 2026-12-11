# templates Specification

## Purpose

TBD - created by archiving change port-driver-base. Update Purpose after archive.

## Requirements

### Requirement: Vendored raymond

`internal/tmpl/raymond` SHALL contain `github.com/mailgun/raymond/v2` v2.0.48 with its MIT
`LICENSE` file and its per-file headers unchanged. Its import paths are rewritten to
`github.com/Supporterino/tarn/internal/tmpl/raymond/...`. It MUST import only the standard
library, so logrus, yaml and testify uses are removed, and no package other than `internal/tmpl`
may import it (ADR 0008).

#### Scenario: Only tmpl imports raymond
- **WHEN** a test in `internal/tmpl` parses the imports of every non-test `.go` file in the module outside `internal/tmpl/`
- **THEN** none of them imports a path that starts with `github.com/Supporterino/tarn/internal/tmpl/raymond`

#### Scenario: Standard library only
- **WHEN** the same test parses the imports of every `.go` file under `internal/tmpl/raymond`
- **THEN** every import is a standard-library path or a path inside `internal/tmpl/raymond`

#### Scenario: License kept
- **WHEN** the test reads `internal/tmpl/raymond/LICENSE`
- **THEN** the file exists and contains `The MIT License`

### Requirement: Handlebars 4.7.8 escaping

`{{ expr }}` output SHALL be HTML-escaped with Handlebars 4.7.8's table: `&`→`&amp;`,
`<`→`&lt;`, `>`→`&gt;`, `"`→`&quot;`, `'`→`&#x27;`, `` ` ``→`&#x60;`, `=`→`&#x3D;`. `{{{ expr }}}`
output MUST NOT be escaped. Ported from handlebars 4.7.8 `escapeExpression`
(`docs/compatibility.md` §4).

#### Scenario: Escaped value
- **WHEN** `{{ parameters.weird }}` is rendered with `parameters.weird` = ``a&b<c>"d'e`f=g``
- **THEN** the output is ``a&amp;b&lt;c&gt;&quot;d&#x27;e&#x60;f&#x3D;g``

#### Scenario: Triple-stash not escaped
- **WHEN** `{{{ parameters.weird }}}` is rendered with the same value
- **THEN** the output is ``a&b<c>"d'e`f=g``

### Requirement: Golden corpus

`(*tmpl.Renderer).Render(template string, data any) (string, error)` SHALL produce, for every
vector in `internal/tmpl/testdata/upstream-golden.json`, exactly the vector's `output`. The
vectors cover plain paths, segment literals (`parameters.[csi.storage.k8s.io/pvc/name]`),
escaping, triple-stash, missing values (empty string) and `#if`/`else`. Data is the vector's
`context` decoded into `map[string]any`.

#### Scenario: Segment literal
- **WHEN** `{{ parameters.[csi.storage.k8s.io/pvc/namespace] }}-{{ parameters.[csi.storage.k8s.io/pvc/name] }}` is rendered with namespace `db` and name `data-postgres-0`
- **THEN** the output is `db-data-postgres-0`

#### Scenario: Missing value
- **WHEN** `{{ parameters.missing }}` is rendered
- **THEN** the output is the empty string and the error is nil

#### Scenario: Conditional
- **WHEN** `{{#if parameters.fsType}}fs-{{ parameters.fsType }}{{else}}nofs{{/if}}` is rendered with `fsType` `ext4`, and again without `fsType`
- **THEN** the outputs are `fs-ext4` and `nofs`

#### Scenario: Every vector
- **WHEN** the golden test runs every vector of `upstream-golden.json`
- **THEN** each output equals the vector's `output`

### Requirement: Compiled-template cache

`tmpl.NewRenderer()` SHALL return a `*Renderer` that compiles each distinct template string once
and reuses the compiled template on later `Render` calls. It MUST be safe for concurrent use and
hold no package-level state. A template that fails to parse returns an error that names the
parse failure. Failed templates are not cached.

#### Scenario: Compiled once
- **WHEN** one `Renderer` renders `pv-{{ name }}` three times with different data
- **THEN** the outputs differ by name and the renderer's compile counter (an unexported field read by an in-package test) is 1

#### Scenario: Parse error
- **WHEN** `{{#if name}}x` (unclosed block) is rendered
- **THEN** `Render` returns a non-nil error and the empty string

#### Scenario: Concurrent renders
- **WHEN** 16 goroutines render the same and different templates concurrently under `go test -race`
- **THEN** no data race is reported and every output is correct
