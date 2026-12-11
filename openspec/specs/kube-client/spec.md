# kube-client Specification

## Purpose

TBD - created by archiving change port-driver-base. Update Purpose after archive.

## Requirements

### Requirement: Lazy client

`kube.New(factory) *Client` SHALL build the clientset on the first API call and reuse it after
that. A nil factory uses `rest.InClusterConfig` + `kubernetes.NewForConfig`. A factory error is
returned wrapped and is not cached, so the next call retries. `kube.NewForClientset(cs)` wraps
an existing clientset. Ported from `src/driver/index.js` `getDefaultKubernetsConfigInstance`.

#### Scenario: Not built until used
- **WHEN** `New` is given a factory that counts calls, and no method is called
- **THEN** the count is 0

#### Scenario: Built once
- **WHEN** two `GetPVC` calls are made through a factory returning a fake clientset
- **THEN** the factory ran once

#### Scenario: Factory error retried
- **WHEN** the factory fails once with `errors.New("no cluster")` and then succeeds
- **THEN** the first `GetPVC` returns an error that wraps `no cluster`, and the second succeeds

### Requirement: Find PersistentVolume by volume handle

`(*Client).FindPVByVolumeHandle(ctx, driverName, handle string) (*corev1.PersistentVolume, error)`
SHALL list PersistentVolumes page by page (`ListOptions.Continue`, no limit). It returns the
first PV whose `spec.csi` is non-nil with `driver == driverName` and `volumeHandle == handle`,
stopping at the first match or when `continue` is empty. Ported from `src/driver/index.js`
`getDerivedVolumeContext` (`findPVByDriverHandle`).

#### Scenario: Found on the second page
- **WHEN** a fake clientset with a list reactor serves page 1 (PV `a`, handle `v1`, driver `other`; plus a non-CSI NFS PV), `continue: "t1"`, then page 2 (PV `b`, driver `org.democratic-csi.nfs`, handle `v1`) for `Continue: "t1"`
- **THEN** `FindPVByVolumeHandle(ctx, "org.democratic-csi.nfs", "v1")` returns PV `b`, the reactor saw `Continue` values `""` then `"t1"`, and no nil-pointer panic occurs

#### Scenario: Stops at first match
- **WHEN** page 1 already contains the matching PV and has `continue: "t1"`
- **THEN** exactly one list call is made

#### Scenario: Not found
- **WHEN** no page has a matching PV
- **THEN** the result is `nil, nil` after the last page

#### Scenario: Empty arguments
- **WHEN** `driverName` or `handle` is empty
- **THEN** the result is `nil, nil` and no list call is made

#### Scenario: List error
- **WHEN** the reactor returns an error
- **THEN** the error is returned wrapped with context, and `errors.Is` finds the original

### Requirement: Read a PersistentVolumeClaim

`(*Client).GetPVC(ctx, name, namespace string) (*corev1.PersistentVolumeClaim, error)` SHALL
read the claim with `CoreV1().PersistentVolumeClaims(namespace).Get`. Errors are wrapped so
that `apierrors.IsNotFound` still works on them. Ported from `src/driver/index.js`
`getPersistentVolumeClaim`.

#### Scenario: Claim with annotation
- **WHEN** the fake clientset holds PVC `db/data-0` with annotation `democratic-csi.org/config: "zfs: {}"`
- **THEN** `GetPVC(ctx, "data-0", "db")` returns it with that annotation

#### Scenario: Missing claim
- **WHEN** the claim does not exist
- **THEN** the error satisfies `apierrors.IsNotFound`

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
