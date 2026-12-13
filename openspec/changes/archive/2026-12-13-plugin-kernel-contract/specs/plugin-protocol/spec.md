# plugin-protocol — accepted target delta

## Purpose

Manifest, host negotiation, provisioning plans and failure recovery. This capability is part of the planned plugin platform, not a claim of current implementation.

## ADDED Requirements

### Requirement: Declared identity and capabilities

The core SHALL negotiate plugin identity, version and protocol compatibility and expose only declared supported capabilities; manifests SHALL declare supported OS/architecture tuples and configuration/UI metadata.

Trace: [RF-012](../../../../../../docs/01-functional/plugins.md); verification: TC-016, TC-027.

#### Scenario: Compatible manifest
- **WHEN** a plugin package advertises a supported host and compatible protocol
- **THEN** the core accepts its identity and reports its declared capabilities separately from game status

#### Scenario: Incompatible handshake
- **WHEN** a launched plugin reports an incompatible protocol or unexpected identity
- **THEN** the core refuses operational activation and reports incompatibility without launching a game

#### Scenario: Unsupported optional capability
- **WHEN** a plugin does not advertise players or game add-ons
- **THEN** clients receive capability metadata that allows those functions to be omitted rather than presented as available

#### Scenario: Plugin versus game plugins
- **WHEN** a game does not support in-game mods or plugins
- **THEN** the NaviServer adapter remains installable if its declared host/protocol requirements are met

### Requirement: Plugin-specific provisioning and import

The core SHALL orchestrate plugin-specific download, dependency preparation, installation, game updates and import of an existing installation with progress and explicit results, without imposing Java on all types.

Trace: [RF-016](../../../../../../docs/01-functional/plugins.md); verification: TC-020.

#### Scenario: Fresh installation
- **WHEN** an administrator creates a supported game instance
- **THEN** its plugin prepares its required artifacts and runtime and the core records the association and outcome

#### Scenario: Existing installation
- **WHEN** an administrator imports a supported existing installation
- **THEN** the plugin validates its files/configuration and the core registers it without recreating or moving its game data

#### Scenario: Failed or cancelled preparation
- **WHEN** a provider fails or the operator cancels before completion
- **THEN** the operation reports failure/cancellation and does not publish a ready instance from partial work or delete pre-existing imported files

#### Scenario: Game binary update
- **WHEN** an authorized operator updates a stopped game instance through its adapter
- **THEN** the plugin performs the game-specific update separately from updating the NaviServer plugin package

### Requirement: Core-owned game lifecycle

The core SHALL launch and supervise games from plugin-supplied execution/stop descriptions, retain process handles, pipes, logs and state, and avoid mandatory Java commands or transport assumptions.

Trace: [RF-018](../../../../../../docs/01-functional/plugins.md); verification: TC-022, TC-023.

#### Scenario: Non-Java execution plan
- **WHEN** a plugin returns an executable, arguments, working directory and required environment without Java
- **THEN** the core starts and tracks that game without ensuring a Java runtime

#### Scenario: Game-specific stop
- **WHEN** the operator requests stop for a running game
- **THEN** the core uses its accepted game-specific stop description rather than an unconditional Minecraft command

#### Scenario: Plugin unavailable during stop
- **WHEN** a plugin connection fails after the core has accepted a game execution/stop description
- **THEN** core-owned logs, process status and basic stop/kill control remain available without the failed plugin

#### Scenario: Network declaration
- **WHEN** a plugin declares more than one endpoint or a non-TCP endpoint
- **THEN** port allocation and validation follow the declared protocols without rewriting Java properties for that game

### Requirement: Plugin-failure recovery without game restart

The core SHALL keep running game processes alive when a plugin process fails, distinguish plugin availability from game state, and attempt compatible reconnection/context recovery without duplicate launches.

Trace: [RF-027](../../../../../../docs/01-functional/plugins.md); verification: TC-023.

#### Scenario: Plugin killed with games running
- **WHEN** a plugin process exits while two associated games are running
- **THEN** both original game processes continue, their output remains core-owned and plugin-specific operations report unavailability

#### Scenario: Reconnected plugin
- **WHEN** a replacement compatible plugin connection is established
- **THEN** the core supplies existing server identities and context without reissuing install/start and without changing the original game process identities

#### Scenario: Repeated plugin failures
- **WHEN** reconnection repeatedly fails
- **THEN** the core reports the plugin error independently of game state and does not terminate or relaunch games as a recovery shortcut

#### Scenario: In-flight plugin operation interrupted
- **WHEN** the plugin exits during a stateful operation
- **THEN** the core reports an interrupted outcome and reconciles before retrying any operation that could duplicate side effects

### Requirement: Provider interaction extension

The plugin contract SHALL expose provider-specific consent/authentication requirements and refuse dependent unattended operations until required interaction is resolved; it SHALL NOT imply a universal credential or licensing mechanism.

Trace: [RF-028](../../../../../../docs/01-functional/plugins.md); verification: TC-032.

#### Scenario: Interaction required
- **WHEN** an installation provider requires license consent or authentication that has not been supplied
- **THEN** the plugin reports the unmet interaction and installation does not silently accept terms or claim success

#### Scenario: Java acceptance preserved
- **WHEN** a Java start requires EULA acceptance under RF-011
- **THEN** plugin delegation does not bypass the existing accepted consent target or expand eligibility

#### Scenario: Sensitive provider data
- **WHEN** provider-specific credentials pass through a supported interaction
- **THEN** diagnostic/progress output does not expose credential values
