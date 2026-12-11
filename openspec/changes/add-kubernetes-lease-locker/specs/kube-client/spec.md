## ADDED Requirements

### Requirement: Shared clientset

`(*Client).Clientset() (kubernetes.Interface, error)` SHALL return the client's clientset,
building it lazily with the same caching and retry rules as the other methods, so the lease
lock backend and the PV/PVC reads share one clientset. A nil `*Client` MUST return an error.
Ported from `src/driver/index.js` `getDefaultKubernetsConfigInstance`.

#### Scenario: Same clientset as wrapped
- **WHEN** `NewForClientset(cs).Clientset()` is called
- **THEN** it returns `cs` and a nil error

#### Scenario: Shared with other calls
- **WHEN** a counting factory backs `New`, `Clientset()` is called and then `GetPVC`
- **THEN** the factory ran once

#### Scenario: Factory error
- **WHEN** the factory fails with `errors.New("no cluster")`
- **THEN** `Clientset()` returns an error wrapping `no cluster`
