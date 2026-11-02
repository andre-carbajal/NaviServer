# container-executor

## Purpose

An optional core-owned per-game container backend reuses normalized plans while making effective resource, volume and trust boundaries verifiable.

## ADDED Requirements

### Requirement: Gated compatible backend

References: RF-105, RNF-102.

Container execution SHALL remain optional and require approved G-03 scope/platform/security decisions and a compatible plan. It SHALL resolve immutable image identity and validate installer/runtime environments, endpoints, mounts, user and enforceable limits before creation.

#### Scenario: Unsupported container request

- **WHEN** the host/backend or a mandatory isolation/limit policy cannot be supported
- **THEN** preflight rejects the request rather than silently ignoring requirements or replacing native execution

#### Scenario: Unsafe host access

- **WHEN** a plan requests privileged mode, arbitrary host mounts or a Docker socket without a separately approved policy
- **THEN** the request is rejected before creating an installer or game container

### Requirement: Runtime support acceptance

Local code/test authorization SHALL NOT establish runtime support or deployment approval. A host tuple SHALL NOT be claimed as supported until TC-105 verifies effective limits, network mapping, game-client connection and persistent world behavior on that tuple.

#### Scenario: Code-only authorization is not runtime acceptance

- **WHEN** local executor code and fake-runtime tests pass but TC-105 has not run on a host tuple
- **THEN** the tuple remains unaccepted and the system documentation SHALL not claim verified game/client connectivity, effective limit enforcement, or world persistence

### Requirement: Core owned persistent container lifecycle

References: RF-105, RN-100, RN-104.

Core SHALL own runtime IDs, logs/input, stop/kill/stats and controlled persistent instance storage. Installer completion SHALL only transfer intended outputs. Replacing/removing a runtime MUST NOT implicitly delete persistent game data.

#### Scenario: Game runtime replaced

- **WHEN** an explicitly stopped game container is recreated from its compatible pinned plan
- **THEN** world/config files persist, endpoints map correctly and a single owned container is supervised

#### Scenario: Backup or restore while live

- **WHEN** archive work targets a live owned container
- **THEN** manual operation is rejected and scheduled work defers until stopped with no live runtime

### Requirement: Recoverable runtime identity

References: RF-105, RNF-101.

The executor SHALL reconcile operation journal and stable runtime ownership labels/IDs before creating a replacement after failure. Unknown or conflicting ownership SHALL surface an actionable error, not trigger a blind duplicate launch.

#### Scenario: Crash around creation

- **WHEN** the executor crashes after container creation but before outcome persistence
- **THEN** restart reconciliation discovers the existing owned runtime or reports the conflict without a second game

#### Scenario: Foreign runtime ID

- **WHEN** a stored runtime ID identifies a foreign instance or ownership labels mismatch
- **THEN** control/mutation is rejected rather than operating on the foreign container

### Requirement: Effective limit evidence

References: RF-105, RNF-102.

Claimed container platforms and resource/isolation guarantees SHALL be supported by effective runtime inspection and game-level acceptance evidence, distinct from configuration intent or unit tests.

#### Scenario: Release acceptance

- **WHEN** container support is proposed for a host tuple
- **THEN** tests show actual limit enforcement, TCP/UDP mappings, persistent world/client behavior and graceful/forced exit on that tuple before support is claimed
