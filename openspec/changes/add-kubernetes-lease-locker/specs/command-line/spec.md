## ADDED Requirements

### Requirement: Lock backend override

`cli.Parse` SHALL set `Options.LockBackend` from the env-only variable `TARN_LOCK_BACKEND`
(no flag, no `DEMOCRATIC_CSI_` alias; ADR 0015, ADR 0016). Empty or unset leaves it empty. A
value other than `auto`, `memory` or `kubernetes` MUST fail with
`invalid value "<v>" for TARN_LOCK_BACKEND (choices: auto, memory, kubernetes)`.

#### Scenario: Override read
- **WHEN** `Parse` runs with the required flags and `TARN_LOCK_BACKEND=kubernetes`
- **THEN** `Options.LockBackend` is `kubernetes`

#### Scenario: Unset
- **WHEN** `TARN_LOCK_BACKEND` is unset, and in a second case set to the empty string
- **THEN** `Options.LockBackend` is empty in both cases

#### Scenario: Upstream prefix not read
- **WHEN** only `DEMOCRATIC_CSI_LOCK_BACKEND=kubernetes` is set
- **THEN** `Options.LockBackend` is empty

#### Scenario: Invalid value
- **WHEN** `TARN_LOCK_BACKEND=etcd`
- **THEN** `Parse` returns the error `invalid value "etcd" for TARN_LOCK_BACKEND (choices: auto, memory, kubernetes)`
