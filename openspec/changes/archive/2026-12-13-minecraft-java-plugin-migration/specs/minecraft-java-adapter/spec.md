# minecraft-java-adapter — accepted target delta

## Purpose

Default removable Java plugin with preserved existing data and behavior. This capability is part of the planned plugin platform, not a claim of current implementation.

## ADDED Requirements

### Requirement: Default Java plugin and preservation migration

NaviServer SHALL install Minecraft Java as its default removable plugin and migrate existing Java server associations idempotently without recreation, folder moves or loss of existing configuration and references.

Trace: [RF-025](../../../../../../docs/01-functional/plugins.md); verification: TC-030, TC-017, TC-032.

#### Scenario: Existing instance migration
- **WHEN** an existing database is upgraded to the plugin-aware schema
- **THEN** server IDs, folder names/paths/files, loaders/versions, Java settings, custom args, ports, permissions, public links and backup references are preserved

#### Scenario: Repeated migration
- **WHEN** the same migration runs again after success or resumes after an interrupted backfill
- **THEN** it creates no duplicate server, moves no game files and preserves already assigned associations

#### Scenario: Fresh installation
- **WHEN** NaviServer is installed without existing server data
- **THEN** the Java plugin is present by default and uses the same manifest/lifecycle contract as external plugins

#### Scenario: Java feature parity
- **WHEN** a migrated Java instance uses loaders, runtime selection, add-ons, console, backups or public/CLI operations
- **THEN** delegation preserves existing behavior and accepted policies including the explicit EULA target

#### Scenario: Missing default after intentional removal
- **WHEN** an administrator has removed an unused default Java plugin
- **THEN** ordinary daemon restart does not silently reinstall it as though the installation were fresh
