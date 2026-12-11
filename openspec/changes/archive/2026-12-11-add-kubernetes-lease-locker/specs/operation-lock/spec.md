## MODIFIED Requirements

### Requirement: Backend selection

`internal/oplock` SHALL export `BackendAuto` (`"auto"`), `BackendMemory` (`"memory"`) and
`BackendKubernetes` (`"kubernetes"`). `oplock.New(b Backend) (Locker, error)` SHALL return the
memory backend for `BackendMemory`. For `BackendKubernetes` it MUST return the error
`operation lock backend "kubernetes" needs a Kubernetes client; build it with internal/oplock/kube`;
for any other value `unknown operation lock backend "<b>"`.

#### Scenario: Memory backend
- **WHEN** `New(BackendMemory)` is called
- **THEN** it returns a usable `Locker` and a nil error

#### Scenario: Unknown backend
- **WHEN** `New("kubernetes")` and `New("bogus")` are called
- **THEN** both return a nil `Locker` and an error; the first error's text is `operation lock backend "kubernetes" needs a Kubernetes client; build it with internal/oplock/kube` and the second is `unknown operation lock backend "bogus"`

## ADDED Requirements

### Requirement: Backend names

`oplock.ParseBackend(s string) (Backend, error)` SHALL accept exactly `auto`, `memory` and
`kubernetes` (case-sensitive) and return the matching constant; anything else MUST return an
error `invalid operation lock backend "<s>" (choices: auto, memory, kubernetes)`.

#### Scenario: Valid names
- **WHEN** `ParseBackend` is called with `auto`, `memory` and `kubernetes`
- **THEN** it returns `BackendAuto`, `BackendMemory` and `BackendKubernetes` with nil errors

#### Scenario: Invalid name
- **WHEN** `ParseBackend("Memory")` is called
- **THEN** the error text is `invalid operation lock backend "Memory" (choices: auto, memory, kubernetes)`
