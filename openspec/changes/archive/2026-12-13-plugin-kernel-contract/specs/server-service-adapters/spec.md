# server-service-adapters — accepted target delta

## Purpose

Reusable console/files, metrics, backup policy and optional integrations. Some server-service and operation-routing behavior has focused implementation evidence in `docs/04-quality-operations/plugin-implementation-evidence.md`; that evidence does not imply full cross-platform or production acceptance.

## ADDED Requirements

### Requirement: Reusable console and file services

NaviServer SHALL provide common console and file services with plugin-specific adaptations while retaining existing caller authorization, server association and core-owned log transport.

Trace: [RF-019](../../../../../../docs/01-functional/plugins.md); verification: TC-024.

#### Scenario: Adapted console
- **WHEN** an authorized operator sends a command to a plugin-supported console
- **THEN** the adapter applies game-specific semantics while the core records/routes the operation for that server

#### Scenario: Scoped files
- **WHEN** a scoped operator requests another server file or plugin action
- **THEN** the API denies access despite the presence of a plugin UI or adapter

#### Scenario: Backend trust boundary
- **WHEN** an administrator installs a trusted backend plugin
- **THEN** documentation/warnings state that it can access daemon-readable files and commands; ordinary API path checks are not described as a sandbox

### Requirement: Common and additional metrics

NaviServer SHALL provide CPU, RAM and disk metrics and accept plugin-declared additional metric descriptors and optional player information without manufacturing values for unavailable capabilities.

Trace: [RF-020](../../../../../../docs/01-functional/plugins.md); verification: TC-025.

#### Scenario: Common resource metrics
- **WHEN** a supported game runs without player-query capability
- **THEN** common resource metrics remain available while player counts/lists are omitted

#### Scenario: Additional metric
- **WHEN** a plugin advertises and supplies an additional named metric with type/unit information
- **THEN** the client can display that metric without a game-specific core branch

#### Scenario: Unavailable observation
- **WHEN** a previously available plugin metric cannot currently be collected
- **THEN** the response distinguishes missing/unavailable data from a measured zero

### Requirement: Core backups with plugin selection and actions

The core SHALL own backup compression, scheduling, retention and restore orchestration, only with the game STOPPED and no live process, using plugin-declared included/excluded files and stopped-data preparation/completion actions.

Trace: [RF-021](../../../../../../docs/01-functional/plugins.md); verification: TC-026.

#### Scenario: Selected files and hooks
- **WHEN** a scheduled or manual backup uses a plugin policy with include/exclude selections and pre/post actions
- **THEN** the core executes the policy, archives only the selected allowed data and applies common retention after a successful result

#### Scenario: Preparation fails
- **WHEN** a required preparation action fails or the plugin disconnects before preparation is confirmed
- **THEN** the core does not report a consistent successful backup and surfaces failure and any required cleanup

#### Scenario: Completion fails
- **WHEN** archive creation succeeds but a completion/resume action fails
- **THEN** the archive outcome and recovery-action failure are reported distinctly and the server is not silently claimed healthy

#### Scenario: Restore existing or new
- **WHEN** an authorized operator restores into a compatible stopped instance or a new instance
- **THEN** the core preserves archive/type identity and delegates game-specific validation/configuration instead of always constructing Minecraft Java settings

#### Scenario: Escaping backup selection
- **WHEN** a plugin declaration attempts to archive paths outside the agreed server selection boundary
- **THEN** the core rejects that declaration under the specified path policy; this does not sandbox the trusted plugin process

### Requirement: Optional plugin integrations

The public contract SHALL let plugins declare optional integrations and operations in addition to server-type support, with discoverable capabilities and existing caller authorization on core-facing routes.

Trace: [RF-023](../../../../../../docs/01-functional/plugins.md); verification: TC-028.

#### Scenario: Optional integration declared
- **WHEN** a plugin supplies an optional integration operation and corresponding UI contribution
- **THEN** the core registers it under that plugin rather than requiring a hardcoded game integration

#### Scenario: Unauthorized integration call
- **WHEN** a caller without required administrator/server permissions invokes an integration through the core
- **THEN** the core rejects the request even if the client bypasses UI visibility

#### Scenario: Integration unavailable
- **WHEN** the plugin providing an optional operation disconnects
- **THEN** that operation fails visibly without blocking unrelated common core services

### Requirement: All backups require stopped games

The core SHALL require STOPPED and no live game process for every backup and hold an instance lifecycle lease throughout it. It SHALL NOT stop games automatically for backups.

#### Scenario: Manual backup of active game
- **WHEN** a manual backup targets an active or transitioning game
- **THEN** the request is rejected as a conflict before publishing a backup job

#### Scenario: Scheduled backup of active game
- **WHEN** a scheduled backup becomes due while its game is active
- **THEN** it is deferred without stopping the game or marking the schedule successfully completed

#### Scenario: Start races with backup
- **WHEN** a game start races with a backup holding its instance lifecycle lease
- **THEN** only one operation can proceed and no archive is created while the game is running
