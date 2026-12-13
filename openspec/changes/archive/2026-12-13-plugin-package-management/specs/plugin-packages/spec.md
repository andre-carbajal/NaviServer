# plugin-packages — accepted target delta

## Purpose

GitHub release installation, compatibility and guarded update/removal. This capability is part of the planned plugin platform, not a claim of current implementation.

## ADDED Requirements

### Requirement: Install versioned GitHub release packages

Administrators SHALL install prebuilt versioned plugin packages from a GitHub repository URL without rebuilding NaviServer, with host/contract checks, explicit trust information and failure-safe activation.

Trace: [RF-013](../../../../../../docs/01-functional/plugins.md); verification: TC-015, TC-016.

#### Scenario: Supported release package
- **WHEN** an administrator selects a compatible release asset for the host
- **THEN** the daemon installs it, records identity/version/source and exposes activation outcome without compiling repository code

#### Scenario: Unsupported host
- **WHEN** a manifest/release lacks support for the host OS or architecture
- **THEN** installation is rejected before activation without pretending that daemon platform support implies plugin support

#### Scenario: Invalid or interrupted download
- **WHEN** a release asset is malformed, incomplete or fails package verification
- **THEN** no partial installation is exposed as active and an existing installed version remains usable

#### Scenario: Unprivileged installation
- **WHEN** a non-admin caller submits a plugin repository URL
- **THEN** the daemon rejects the request

#### Scenario: Trust acknowledgement
- **WHEN** an administrator is about to install external executable code
- **THEN** the interface explains daemon-level command/file permissions and does not equate GitHub availability with trust

### Requirement: Guard plugin removal

The daemon SHALL block removal of any plugin with associated server records, including stopped servers and the default Java plugin, and SHALL permit removal once no associated servers remain.

Trace: [RF-014](../../../../../../docs/01-functional/plugins.md); verification: TC-017, TC-019.

#### Scenario: Stopped associated server
- **WHEN** an administrator removes a plugin that still has a stopped associated server
- **THEN** removal is rejected and reports the blocking association

#### Scenario: Unused default Java plugin
- **WHEN** an administrator removes the default Java plugin after all its associated server records have been removed
- **THEN** removal is permitted under the same rule as other plugins

#### Scenario: Concurrent new association
- **WHEN** a provisioning/import operation races with removal for the same plugin
- **THEN** synchronization prevents a server record from becoming associated with an already removed plugin

### Requirement: Stopped-server plugin updates

The daemon SHALL support manual and configurable automatic plugin-package updates and defer activation until all associated servers are stopped, without stopping games automatically to satisfy that condition.

Trace: [RF-015](../../../../../../docs/01-functional/plugins.md); verification: TC-018, TC-019.

#### Scenario: Running associated game
- **WHEN** a manual or automatic update is requested while an associated game runs
- **THEN** activation is deferred with a visible reason and the game is not stopped

#### Scenario: Stopped eligible update
- **WHEN** all associated servers are stopped and a compatible package passes validation
- **THEN** the daemon activates the version safely and records the new version/outcome

#### Scenario: Start versus update
- **WHEN** a game start races with plugin activation
- **THEN** one coordinated decision wins so no active game uses a replacing plugin lifecycle and start is never accepted from stale status checks

#### Scenario: Concurrent configuration or backup
- **WHEN** an update overlaps a stateful plugin operation for stopped servers
- **THEN** activation waits or rejects safely rather than replacing code midway through the operation

#### Scenario: Automatic-update setting
- **WHEN** an administrator configures the plugin update mode
- **THEN** the choice persists and automatic attempts obey the same compatibility and stopped-server guards

#### Scenario: Failed activation
- **WHEN** the new package fails handshake or activation
- **THEN** the previous usable package is retained/restored and failure is reported without a partially active version
