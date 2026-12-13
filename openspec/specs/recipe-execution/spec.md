# recipe-execution Specification

## Purpose

Normalize recipe-backed execution through core ownership while preserving legacy Java instances, callers, backups and provider consent.

## Requirements

### Requirement: Core owned local plans

References: RF-101, RN-100.

The core SHALL validate and execute a normalized local plan with executable/argv, workdir, environment, protocol-aware endpoints, readiness and supported stop policy. Provider processes MUST NOT own indispensable game handles or launch another copy.

#### Scenario: Non Java launch

- **WHEN** a compatible non-Java recipe is provisioned and explicitly started
- **THEN** the core launches exactly one game without requiring Java and owns its logs, input, lifecycle and exit observation

#### Scenario: Readiness timeout

- **WHEN** the game remains alive but fails its declared readiness check within its configured timeout
- **THEN** the operation reports a failed start and applies its defined stop/cleanup policy, not a false ready state

#### Scenario: TCP and UDP allocation

- **WHEN** a plan declares TCP/UDP endpoints or overlapping ranges
- **THEN** the allocator validates each protocol/range and game mapping before launch, reports conflicts and never leaves stale configuration

#### Scenario: Provider lost

- **WHEN** the provider exits while the game runs and reconnects later
- **THEN** the core retains the original game/log/control handles, exposes provider unavailability and restores context without launch replay

### Requirement: Validated recipe environment

References: RF-101, RNF-102.

The recipe environment MUST reject loader injection and process-control overrides. It MAY set `LD_LIBRARY_PATH` only to `.` to load colocated shared libraries from the validated instance working directory; arbitrary library paths remain forbidden.

#### Scenario: Self-contained native libraries

- **WHEN** a trusted, digest-pinned Linux game archive ships native libraries beside its executable
- **THEN** the core resolves `LD_LIBRARY_PATH=.` from the validated instance directory and rejects absolute, parent-relative or alternate loader paths

### Requirement: Explicit consent and validated creation

References: RF-101, RN-102, RNF-100.

The core SHALL authorize and validate final creation/configuration inputs independently of custom UI, enforce provider terms/credential prerequisites and preserve the accepted explicit Java EULA gate. Selecting a recipe or flow MUST NOT count as consent.

#### Scenario: Pending consent

- **WHEN** a start or required provider download lacks the necessary explicit consent receipt
- **THEN** the relevant action is refused with an actionable pending requirement for every caller including CLI and public-link paths

#### Scenario: Recipe receipt is stale or forged

- **WHEN** a recipe provision omits a required term, uses a stale term version, duplicates a receipt, or claims a different user/time
- **THEN** the core rejects the request before downloading the pinned artifact

#### Scenario: Canceled provisioning

- **WHEN** a provisioning operation fails or is canceled
- **THEN** no partially installed instance is silently committed as ready and no pre-existing imported world is deleted

### Requirement: Legacy preservation

References: RF-103, RNF-101.

Migration SHALL be additive and repeatable and preserve existing IDs, folders/world files, Java configuration, users/permissions, public links and backup associations. Supported legacy Web/CLI/API clients SHALL retain their documented behavior during the declared compatibility window.

#### Scenario: Repeat migration

- **WHEN** a disposable legacy installation is migrated twice
- **THEN** instance identities and file hashes/references remain unchanged and no duplicate instances or automatic start occurs

#### Scenario: Compatibility rollback

- **WHEN** an implementation is rolled back
- **THEN** rollback uses a verified compatible reader/schema or a rehearsed stopped full snapshot, not an assumed destructive schema downgrade

### Requirement: Common services and stopped backups

References: RF-101, RF-103, RN-104.

Core SHALL retain common console/files/resources and archive scheduling/retention while adapters supply only game semantics. Backup/restore SHALL require STOPPED state and absence of a live execution handle; conflicting mutations SHALL serialize per instance.

#### Scenario: Active backup attempt

- **WHEN** manual backup or restore targets an active instance
- **THEN** the operation is denied without implicitly stopping the game; scheduled backups defer

#### Scenario: Restore new destination

- **WHEN** a portable archive is restored into a new stopped instance
- **THEN** type/revision compatibility and destination endpoints are validated, credentials are resolved separately and source network values are not blindly reused

#### Scenario: Concurrent start and mutation

- **WHEN** start races update, restore or backup
- **THEN** only a compatible serialized operation proceeds and no double launch or unsafe archive is produced
