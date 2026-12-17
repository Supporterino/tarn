# iscsi-initiator Specification

## Purpose

TBD - created by archiving change add-node-iscsi-attacher. Update Purpose after archive.

## Requirements

### Requirement: Client construction and command execution

`iscsi.New(Options{Runner, Timeout, Logger, LookupHost})` SHALL return a `Client` that runs every
command as `command.Cmd{Name: "iscsiadm", Args: …, Timeout: …}` without a shell or sudo. A zero
`Timeout` means 30 s. A nil `Logger` discards, and a nil `LookupHost` uses the stdlib resolver.
Ported from `src/utils/iscsi.js` `constructor` and `exec`. `ISCSI_DEFAULT_TIMEOUT` reaches the
client through `command.Timeouts.ISCSI`.

#### Scenario: Binary name and timeout
- **WHEN** a client built with `Timeout: 45s` runs `Login`
- **THEN** the Fake sees `Name` `iscsiadm`, `Sudo` false and `Timeout` 45s

#### Scenario: Default timeout
- **WHEN** a client built with `Timeout: 0` runs `GetSessions`
- **THEN** the Fake sees `Timeout` 30s

### Requirement: Command log line with CHAP redaction

Before each command the client SHALL log at info `executing iscsi command: iscsiadm <args joined
by space>`. If an argument equals `node.session.auth.password` or `node.session.auth.password_in`
after trimming and the next argument is `--value`, the argument after `--value` SHALL be logged as
`redacted`. Ported from `src/utils/iscsi.js` `exec`.

#### Scenario: Password redacted in the log line
- **WHEN** `CreateNodeDBEntry` updates `node.session.auth.password` to `s3cret` for target `iqn.x:v1`, portal `10.0.0.1:3260`
- **THEN** the log contains `executing iscsi command: iscsiadm -m node -T iqn.x:v1 -p 10.0.0.1:3260 -o update --name node.session.auth.password --value redacted` and no record contains `s3cret`

#### Scenario: password_in redacted
- **WHEN** `node.session.auth.password_in` is updated to `mutual1`
- **THEN** the logged value is `redacted` and `mutual1` appears in no record

### Requirement: Secrets scrubbed from errors

If a command whose argv carries a redacted value fails, the client SHALL return an error in which
every occurrence of that value in the captured stdout and stderr is replaced by `redacted`.
`errors.As` SHALL still yield a `*command.ExitError` with the original exit code. Tarn addition
(the request's secret constraint).

#### Scenario: Echoed password scrubbed
- **WHEN** the update of `node.session.auth.password` to `s3cret` exits 7 with stderr `invalid value s3cret`
- **THEN** the error text contains `invalid value redacted`, not `s3cret`, and its `ExitError` exit code is 7

### Requirement: ListInterfaces

`ListInterfaces` SHALL run `iscsiadm -m iface -o show`. Empty stdout SHALL return an empty list.
Otherwise each line `<name> <transport>,<hwaddress>,<ipaddress>,<net_ifacename>,<initiatorname>`
SHALL give one `Interface` in which `<empty>` becomes an empty value. Ported from
`src/utils/iscsi.js` `listInterfaces` and `getIscsiValue`.

#### Scenario: Recorded iface list
- **WHEN** stdout is the recorded `testdata/iface-show.txt` with line `default tcp,<empty>,<empty>,<empty>,<empty>`
- **THEN** the result holds `{Name: default, Transport: tcp}` with every other field empty

### Requirement: ShowInterface

`ShowInterface(iface)` SHALL run `iscsiadm -m iface -o show -I <iface>` and return a map. Each
line that does not start with `#` and contains `=` SHALL map its trimmed key to the trimmed text
between the first and second `=`, with `<empty>` mapped to `""`. Lines without `=` SHALL be
skipped (upstream throws). Ported from `src/utils/iscsi.js` `showInterface`.

#### Scenario: Recorded iface detail
- **WHEN** stdout is the recorded `testdata/iface-show-default.txt`
- **THEN** the map has `iface.iscsi_ifacename` `default` and `iface.hwaddress` `""`, and comment lines are absent

### Requirement: CreateNodeDBEntry

`CreateNodeDBEntry(iqn, portal, attrs)` SHALL run `iscsiadm -m node -T <iqn> -p <portal> -o new`.
Then, for each attribute in the given order, it SHALL run `iscsiadm -m node -T <iqn> -p <portal>
-o update --name <name> --value <value>`. The first failure SHALL be returned. Ported from
`src/utils/iscsi.js` `createNodeDBEntry`.

#### Scenario: Entry with two attributes
- **WHEN** attributes are `node.startup=manual` then `node.session.auth.authmethod=CHAP`
- **THEN** the Fake sees, in order, `-o new`, then `-o update --name node.startup --value manual`, then `-o update --name node.session.auth.authmethod --value CHAP`

### Requirement: Node DB failure retry

An attribute update that fails with stderr containing `Could not execute operation on all records:
encountered iSCSI database failure` SHALL be retried after 1 s, at most 5 attempts in total. Other
failures and the fifth failure SHALL be returned at once. The wait SHALL honour ctx. Ported from
`src/utils/iscsi.js` `createNodeDBEntry` (Red Hat bz 884427).

#### Scenario: Two DB failures then success
- **WHEN** the update fails twice with that stderr and then succeeds (under `testing/synctest`)
- **THEN** it ran three times at 1 s intervals and `CreateNodeDBEntry` returns nil

#### Scenario: Other error not retried
- **WHEN** the update exits 2 with stderr `no records found`
- **THEN** it ran once and the error is returned

### Requirement: DeleteNodeDBEntry

`DeleteNodeDBEntry(iqn, portal)` SHALL run `iscsiadm -m node -T <iqn> -p <portal> -o delete` and
return its error. Ported from `src/utils/iscsi.js` `deleteNodeDBEntry`.

#### Scenario: Delete argv
- **WHEN** `DeleteNodeDBEntry("iqn.x:v1", "10.0.0.1:3260,1")` runs
- **THEN** the Fake sees `iscsiadm -m node -T iqn.x:v1 -p 10.0.0.1:3260,1 -o delete`

### Requirement: GetSessions

`GetSessions` SHALL run `iscsiadm -m session`. Exit 21, or empty stdout, SHALL return an empty
list. Each non-empty line `<proto>: [<id>] <portal>,<tpgt> <iqn> …` SHALL give `Session{Protocol,
ID, Portal, TargetPortalGroupTag, IQN}`. Other failures SHALL be returned. Ported from
`src/utils/iscsi.js` `getSessions`.

#### Scenario: Recorded sessions incl. IPv6
- **WHEN** stdout is the recorded `testdata/session.txt` with `tcp: [3] [fd00::1]:3260,1 iqn.x:v2 (non-flash)`
- **THEN** that session has ID 3, Portal `[fd00::1]:3260`, tag `1`, IQN `iqn.x:v2`, protocol `tcp`

#### Scenario: No sessions
- **WHEN** the command exits 21
- **THEN** `GetSessions` returns an empty list and no error

### Requirement: GetSessionsDetails grouping

`GetSessionsDetails` SHALL run `iscsiadm -m session -P 3`, with the exit-21 and empty rules of
`GetSessions`. It SHALL drop the first two lines and start a session at every `Current Portal:` line
under the last `Target:` line. Top-level `key: value` lines SHALL be stored under snake_case keys,
with `target` cut at the first space. Ported from `src/utils/iscsi.js` `getSessionsDetails`.

#### Scenario: Two sessions of one target
- **WHEN** stdout is the recorded `testdata/session-P3-multipath.txt` (one target, two portals)
- **THEN** two sessions are returned, each with `target` `iqn.x:v1` and its own `persistent_portal` such as `10.0.0.1:3260,1`

### Requirement: GetSessionsDetails sections and devices

A line of only `*` SHALL open the section named by the next line (lowercase, spaces→`_`, non-word
characters removed). Keys of `negotiated_iscsi_params` SHALL be snake_cased. In
`attached_scsi_devices`, `Host Number` SHALL give the host number and state, and each following
`scsiN Channel … Lun:` pair SHALL give `{Channel, ID, LUN, AttachedSCSIDisk, State}`. Ported from
`getSessionsDetails`.

#### Scenario: Attached disk parsed
- **WHEN** stdout is the recorded `testdata/session-P3.txt` with `scsi2 Channel 00 Id 0 Lun: 0` / `Attached scsi disk sdb State: running`
- **THEN** the session's devices hold `{Channel: 00, ID: 0, LUN: 0, AttachedSCSIDisk: sdb, State: running}` and the host state is `running`

#### Scenario: Golden parse
- **WHEN** each recorded `-P 3` fixture is parsed
- **THEN** the result equals its committed `.golden.json` (`cmp.Diff` empty)

### Requirement: GetSession portal matching

`GetSession(iqn, portal)` SHALL return the first session from `GetSessions` whose IQN equals `iqn`
and whose portal equals one of: `portal`, `<host>:<port>`, `<ip>:<port>`, `[<host>]:<port>` or
`[<ip>]:<port>`, where host and port come from `ParsePortal(portal)`. If no session matches it SHALL
return not found and no error. Ported from `src/utils/iscsi.js` `getSession`.

#### Scenario: Hostname portal matched by address
- **WHEN** portal is `san.example:3260`, the resolver maps `san.example` to `10.0.0.1` and a session `10.0.0.1:3260` for the IQN exists
- **THEN** that session is returned

#### Scenario: Other IQN not matched
- **WHEN** the only session on the portal has another IQN
- **THEN** `GetSession` reports not found

### Requirement: GetSession hostname lookup

`GetSession` SHALL call `LookupHost` only when the portal host, without `[`/`]`, is not an IP
address, and SHALL use the first address returned. A lookup failure SHALL be logged as `failed to
lookup hostname: host - <host>, error - <err>` and SHALL not fail the call. When there is no address,
the address forms SHALL use `--------------------------------------`. Ported from `getSession`
(fix #393).

#### Scenario: IP portal skips lookup
- **WHEN** portal is `10.0.0.1:3260`
- **THEN** `LookupHost` is never called

#### Scenario: Lookup failure
- **WHEN** `LookupHost` fails for `bad.example` and no session has portal `bad.example:3260`
- **THEN** the failure line is logged and not found is returned without error

### Requirement: DiscoverTargets

`DiscoverTargets(portal)` SHALL run `iscsiadm -m discovery -t sendtargets -p <portal>`. Empty stdout
SHALL return an empty list. Each line `<portal>,<tpgt> <name>` SHALL give `{Portal, TPGT, IQN,
Target}`, where `IQN` and `Target` are the parts of `<name>` before and after its first `:`, as
upstream splits them. Errors SHALL be returned. Ported from `src/utils/iscsi.js` `discoverTargets`.

#### Scenario: Recorded discovery
- **WHEN** stdout is the recorded `testdata/discovery.txt` with `10.0.0.1:3260,1 iqn.2005-10.org.freenas.ctl:vol1`
- **THEN** the target is `{Portal: 10.0.0.1:3260, TPGT: 1, IQN: iqn.2005-10.org.freenas.ctl, Target: vol1}`

### Requirement: Login

`Login(iqn, portal)` SHALL run `iscsiadm -m node -T <iqn> -p <portal> -l`. Exit 15 (already logged
in) SHALL be success, and other failures SHALL be returned. Ported from `src/utils/iscsi.js`
`login`.

#### Scenario: Already logged in
- **WHEN** login exits 15
- **THEN** `Login` returns nil

#### Scenario: Login failure
- **WHEN** login exits 24 with stderr `iscsiadm: Login failed to authenticate`
- **THEN** the error is returned with exit code 24

### Requirement: Logout

`Logout(iqn, portals)` SHALL run `iscsiadm -m node -T <iqn> -p <portal> -u` for each portal in
order. Exit 21 (no matching session) SHALL be ignored, and any other failure SHALL be returned at
once. Ported from `src/utils/iscsi.js` `logout`.

#### Scenario: No session ignored
- **WHEN** logout of two portals exits 21 for the first and 0 for the second
- **THEN** both ran and `Logout` returns nil

### Requirement: RescanSession

`RescanSession(id)` SHALL run `iscsiadm -m session -r <id> --rescan` and return its error. A
negative id SHALL return `cannot scan empty session id` without running anything. Ported from
`src/utils/iscsi.js` `rescanSession` (its inverted guard never fires for session objects, so it is
not reproduced).

#### Scenario: Rescan argv
- **WHEN** `RescanSession(3)` runs
- **THEN** the Fake sees `iscsiadm -m session -r 3 --rescan`

### Requirement: ParsePortal

`ParsePortal(p)` SHALL trim `p`. If it starts with `[`, host is the text up to and including `]`
and port is the text after `]:`. Otherwise it SHALL split at the last `:`, or the whole string is
the host. An empty port SHALL be 3260. A port SHALL be parsed from its leading digits (like
`parseInt`), and a port with none SHALL be an error. Ported from `src/utils/iscsi.js`
`parsePortal`.

#### Scenario: Forms
- **WHEN** `ParsePortal` gets `10.0.0.1`, `san:3261`, `[fd00::1]:3262` and ` [fd00::2] `
- **THEN** it returns `(10.0.0.1, 3260)`, `(san, 3261)`, `([fd00::1], 3262)` and `([fd00::2], 3260)`

#### Scenario: Non-numeric port
- **WHEN** `ParsePortal("san:abc")` is called
- **THEN** it returns an error naming the portal

### Requirement: DevicePathByPortalIQNLUN

`DevicePathByPortalIQNLUN(portal, iqn, lun, lookup)` SHALL return
`/dev/disk/by-path/ip-<host>:<port>-iscsi-<iqn>-lun-<lun>`, where host has `[`/`]` removed. When
`lookup` is true and host is not an IP address, host SHALL be replaced by its first resolved
address, keeping the name if the lookup returns nothing. Ported from `src/utils/iscsi.js`
`devicePathByPortalIQNLUN`.

#### Scenario: IPv4 and IPv6 paths
- **WHEN** called with `10.0.0.1:3260` or `[fd00::1]:3260`, IQN `iqn.x:v1`, LUN `0`, lookup false
- **THEN** the results are `/dev/disk/by-path/ip-10.0.0.1:3260-iscsi-iqn.x:v1-lun-0` and `/dev/disk/by-path/ip-fd00::1:3260-iscsi-iqn.x:v1-lun-0`

### Requirement: Portable tests

`internal/iscsi` SHALL build on darwin and linux. Its unit tests SHALL use only a strict
`command.Fake`, the recorded `iscsiadm` outputs in `testdata/` (each with a comment line naming the
open-iscsi version) and a fake `LookupHost`. No real tool or network may be used.

#### Scenario: Unit suite on macOS
- **WHEN** `go test -race ./internal/iscsi/...` runs on darwin without network
- **THEN** it passes
