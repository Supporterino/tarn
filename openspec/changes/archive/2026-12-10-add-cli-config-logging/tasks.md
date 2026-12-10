## 1. tarn

- [x] 1.1 internal/logging: upstream levels, JSON/text handlers, product=tarn
  - repo: tarn
  - deps: none
  - touches: internal/logging/**
- [x] 1.2 internal/config: Load, expandenv + JSON coercion, Get helpers, Decode, accessors, golden and corpus tests
  - repo: tarn
  - deps: none
  - touches: internal/config/**, go.mod, go.sum
- [x] 1.3 internal/cli: cobra flags, env binding and precedence, csi-mode forms, validation, CSI_VERSION, sandbox path, TARN_LOG_FORMAT, help/version, IgnoredNodeEnv
  - repo: tarn
  - deps: 1.2
  - touches: internal/cli/**, go.mod, go.sum
- [x] 1.4 cmd/tarn: wire parse, logger, Node env debug lines, config load, start-up line, not-implemented exit
  - repo: tarn
  - deps: 1.1, 1.2, 1.3
  - touches: cmd/tarn/**
- [x] 1.5 Change file, roadmap row 01 done, TARN_LOG_FORMAT and JSON field names in compatibility §8
  - repo: tarn
  - deps: 1.4
  - touches: .changes/unreleased/Added-*.yaml, docs/roadmap.md, docs/compatibility.md

### Notes per task

1.1: Implements specs/logging. JSON field renaming and the `service`/`host`/`product`
attributes go in `New` (a `ReplaceAttr` plus `With`). Uses only the standard library: tests use `encoding/json` and
`strings`, not go-cmp, so `go.mod` stays untouched. Update the `Status:` line in `doc.go`.
Request redaction stays for request 02.

1.2: Implements specs/driver-config. Adds `go.yaml.in/yaml/v4` and `github.com/google/go-cmp`.
The golden test reads `testdata/expandenv-golden.json` (never edit it). The corpus test globs
`../../reference/democratic-csi/examples/*.yaml` and `ci/configs/**/*.yaml`, never writes under
`reference/`, and fails on an empty corpus. Test names cite `bin/democratic-csi` and
`src/utils/general.js expandenv`.

1.3: Implements specs/command-line. Adds cobra, pflag and semver/v3. Port the `versionLine` logic
from `cmd/tarn/main.go` here, as an unexported helper used by `Parse`. Task 1.4 deletes the old
copy, because this task does not touch `cmd/tarn`. Parse takes `lookupEnv` and
`stdout`; it never reads `os.Environ` or `os.Args`.

1.4: Implements specs/startup. Changes `run` to `run(argv0, args, environ, stdout, stderr)`
and updates `main_test.go`. Tests write configs to `t.TempDir()`.

1.5: In `docs/compatibility.md` §8 also state the JSON field names (`timestamp`, `level`,
`message`) and the `service`/`host` metadata as part of the contract. Add one change file with `kind: Added` and one user-facing sentence, in the format of
`docs/releasing.md`. Set row 01 in `docs/roadmap.md` to `done`. `docs/driver-matrix.md` has
no status for this building block, so leave it unchanged. Never edit `CHANGELOG.md`.
