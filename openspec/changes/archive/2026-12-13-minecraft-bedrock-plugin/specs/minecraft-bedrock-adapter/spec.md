# minecraft-bedrock-adapter — accepted target delta

## Purpose

Bedrock provisioning, native execution and shared-service conformance. This capability is part of the planned plugin platform, not a claim of current implementation.

## ADDED Requirements

### Requirement: First additional Bedrock integration

The Bedrock plugin SHALL validate the non-Java contract through supported-host installation/import, configuration, lifecycle, console and common backups/metrics; player/add-on functions SHALL appear only if verified and declared.

Trace: [RF-026](../../../../../../docs/01-functional/plugins.md); verification: TC-031, TC-023, TC-026.

#### Scenario: Fresh Bedrock instance
- **WHEN** an administrator provisions Bedrock on a verified supported host with required provider interactions resolved
- **THEN** the plugin obtains the actual server/runtime artifacts and the core launches it without requiring Java

#### Scenario: Bedrock import
- **WHEN** an administrator supplies an existing supported Bedrock installation
- **THEN** the plugin validates and registers it without replacing its existing world/configuration

#### Scenario: Network and settings
- **WHEN** a Bedrock instance declares its actual network endpoints and game settings
- **THEN** the core respects their protocols and plugin mapping instead of assuming the Java TCP port/configuration model

#### Scenario: Reusable services
- **WHEN** a real Bedrock instance runs under NaviServer
- **THEN** core CPU/RAM/disk, console/files and backup selection/hooks work through the shared contract

#### Scenario: Unsupported artifact
- **WHEN** the requested host has no verified usable Bedrock binary/runtime combination
- **THEN** the package/creation flow rejects it rather than advertising unverified support

#### Scenario: Bedrock creation options
- **WHEN** an administrator requests `create.options` from Bedrock's packaged creation screen
- **THEN** the adapter returns only current compatible stable Bedrock server version metadata from the official provider
- **AND** the lookup downloads no game artifact and does not create or change a consent receipt
- **AND** the screen offers no Java loader choices or fabricated historical versions

#### Scenario: Plugin crash during game
- **WHEN** the Bedrock plugin process is terminated while its game is running
- **THEN** the original game remains alive and compatible plugin recovery does not create another game process
