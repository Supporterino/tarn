# logging Specification

## Purpose

TBD - created by archiving change add-cli-config-logging. Update Purpose after archive.

## Requirements

### Requirement: Upstream levels

`internal/logging` SHALL define six levels in upstream's order: `error` (slog.LevelError),
`warn` (slog.LevelWarn), `info` (slog.LevelInfo), `verbose` (`LevelVerbose` = -2), `debug`
(slog.LevelDebug) and `silly` (`LevelSilly` = -8). `ParseLevel(name)` MUST map each name to its
level and return an error for any other name. Ported from `src/utils/logger.js`; the numbers
follow ADR 0010.

#### Scenario: Parse every name
- **WHEN** `ParseLevel` is called with `error`, `warn`, `info`, `verbose`, `debug`, `silly`
- **THEN** it returns 8, 4, 0, -2, -4, -8 respectively and a nil error

#### Scenario: Unknown name
- **WHEN** `ParseLevel("trace")` is called
- **THEN** it returns an error naming `trace`

### Requirement: Level names in output

In both output formats, the `level` field of every record SHALL be exactly the lowercase
upstream name of its level. Ported from `src/utils/logger.js` (winston level names).

#### Scenario: Level names in JSON output
- **WHEN** a logger at `silly` logs one record at each of the six levels
- **THEN** the six JSON lines have `"level"` values `error`, `warn`, `info`, `verbose`, `debug`, `silly`

### Requirement: Level filtering

A logger built with level L SHALL emit only records at L or more severe.

#### Scenario: Info filters verbose and below
- **WHEN** a logger at `info` logs at every level
- **THEN** only the `error`, `warn` and `info` records are written

#### Scenario: Verbose sits between info and debug
- **WHEN** a logger at `verbose` logs at every level
- **THEN** `error`, `warn`, `info` and `verbose` are written and `debug` and `silly` are not

### Requirement: Output formats

`New(level slog.Level, format Format, w io.Writer) *slog.Logger` SHALL write one JSON object per
line to `w` for `FormatJSON`, the default, and slog text lines with slog's default keys for
`FormatText`.
`ParseFormat` MUST accept `json` and `text` and return an error otherwise. Ported from
`src/utils/logger.js` (`winston.format.json()`); text output follows ADR 0010.

#### Scenario: JSON record
- **WHEN** a JSON logger at `info` logs `hello` with attribute `k=v`
- **THEN** the output is one line that decodes as a JSON object containing `hello`, `info` and `k` `v`

#### Scenario: Text record
- **WHEN** a text logger at `info` logs `hello`
- **THEN** the output line contains `level=info` and `msg=hello` and does not start with `{`

#### Scenario: Invalid format
- **WHEN** `ParseFormat("xml")` is called
- **THEN** it returns an error naming `xml`

### Requirement: JSON field names

JSON records SHALL use winston's field names `timestamp`, `level` and `message`, and MUST NOT
contain slog's `time` and `msg`. `timestamp` MUST be UTC in the form of JavaScript
`Date.toISOString()`. Log queries on the published upstream image (`NODE_ENV=production`,
`winston.format.json()`) read these fields. Ported from `src/utils/logger.js`.

#### Scenario: Winston field names
- **WHEN** a JSON logger at `info` logs `hello` with attribute `k=v`
- **THEN** the output is one line that decodes as a JSON object with `message` `hello`, `level` `info`, `k` `v` and a `timestamp` matching `^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\.\d{3}Z$`, and the object has no `msg` and no `time` key

### Requirement: Upstream metadata

Every record from a logger built by `New` SHALL carry upstream's winston `defaultMeta`:
`service=democratic-csi` and `host=<os.Hostname()>`. These are identifiers that log pipelines
read, so they keep upstream's values (ADR 0015). Ported from `src/utils/logger.js`
(`defaultMeta: { service: "democratic-csi", host: os.hostname() }`).

#### Scenario: Metadata in JSON
- **WHEN** a JSON logger logs any record
- **THEN** the decoded object has `service` `democratic-csi` and `host` equal to `os.Hostname()`

#### Scenario: Metadata in text
- **WHEN** a text logger logs any record
- **THEN** the line contains `service=democratic-csi` and `host=`

### Requirement: Product attribute

Every record from a logger built by `New` SHALL also carry the attribute `product=tarn`
(ADR 0015). The package MUST NOT hold a package-level logger.

#### Scenario: Product in JSON
- **WHEN** a JSON logger logs any record
- **THEN** the decoded object has `product` `tarn`

#### Scenario: Product in text
- **WHEN** a text logger logs any record
- **THEN** the line contains `product=tarn`

### Requirement: Secret fields are stripped

`logging.Redact(v any) string` SHALL return compact JSON without HTML escaping. A
`proto.Message` goes through `protosanitizer.StripSecrets` (csi-lib-utils). Its `csi_secret`
fields become `***stripped***` and its keys are the proto snake_case names. Any other value is
encoded with `encoding/json`. No secret value may appear anywhere in the result.

#### Scenario: Plain secrets field
- **WHEN** `Redact(&csi.CreateVolumeRequest{Name: "n", Secrets: map[string]string{"k": "s3cr3t"}})` is called
- **THEN** the result contains `"name":"n"` and does not contain `s3cr3t`

### Requirement: Secret-named fields are redacted

After stripping, `Redact` SHALL replace the value of every top-level key that contains `secret`
(case-sensitive) with the string `redacted`. Ported from `bin/democratic-csi`
`requestHandlerProxy` (`key.includes("secret")`).

#### Scenario: Node stage secrets
- **WHEN** `Redact(&csi.NodeStageVolumeRequest{VolumeId: "v1", Secrets: map[string]string{"password": "hunter2"}})` is called
- **THEN** the result contains `"volume_id":"v1"` and `"secrets":"redacted"`, and does not contain `hunter2`

#### Scenario: Custom field containing secret
- **WHEN** `Redact(map[string]any{"custom_secret_field": "x-token-9", "name": "n"})` is called
- **THEN** the result is `{"custom_secret_field":"redacted","name":"n"}`
