# plugin-web-ui — accepted target delta

## Purpose

Declarative settings, capability-driven UI and packaged global/server screens. This capability is part of the planned plugin platform, not a claim of current implementation.

## ADDED Requirements

### Requirement: Declared game configuration

Plugins SHALL declare their configuration needs and validation so NaviServer can present game-specific settings without universal Java/RAM/loader fields and enforce validation on the backend.

Trace: [RF-017](../../../../../docs/01-functional/plugins.md); verification: TC-021.

#### Scenario: Non-Java form
- **WHEN** an administrator configures a game whose schema has no Java setting
- **THEN** the form renders declared settings without requiring Java fields and valid values reach that plugin configuration

#### Scenario: Invalid direct request
- **WHEN** a caller bypasses the form and sends invalid configuration
- **THEN** backend validation rejects it before applying game files

#### Scenario: Secret setting
- **WHEN** a plugin declares a sensitive configuration value
- **THEN** the UI/API handling does not expose it in general summaries or logs

#### Scenario: Concurrent configuration changes
- **WHEN** two updates target the same instance configuration
- **THEN** the chosen conflict/serialization policy prevents a partial configuration from being applied

### Requirement: Capability-driven global and server screens

The web shell SHALL support plugin-provided global pages and per-server tabs, declarative configuration and additional metrics, hiding unsupported features while retaining caller authorization.

Trace: [RF-022](../../../../../docs/01-functional/plugins.md); verification: TC-027, TC-025.

#### Scenario: Global and server contributions
- **WHEN** an installed compatible plugin provides global and server-specific screens
- **THEN** the shell exposes each in its declared location for eligible users without rebuilding the core frontend

#### Scenario: Missing players or add-ons
- **WHEN** a server type does not declare player-query or game add-on support
- **THEN** the dashboard/detail/public views omit those functions instead of showing unavailable placeholders

#### Scenario: Plugin assets fail
- **WHEN** a plugin page cannot load or its backend is unavailable
- **THEN** the shell shows a localized extension error while common navigation and server controls remain usable

#### Scenario: Declared packaged resources
- **WHEN** a packaged screen references relative resources from its HTML or CSS
- **THEN** the parent loads only the contribution's manifest-declared resources and resolves CSS imports and `url()` references without granting the screen network or same-origin access
- **AND** undeclared, cyclic or over-limit resource sets fail closed with the contained extension error

#### Scenario: Direct route denied
- **WHEN** a caller navigates directly to a plugin page or invokes its bridge without required scope
- **THEN** backend operations remain unauthorized regardless of hidden UI links

### Requirement: Plugin-owned creation forms

NaviServer SHALL display an installed type's declared `create` contribution in
the Dashboard modal after type selection. Creation operations SHALL require
administrator authorization and bind the manifest type without existing server
context. The core SHALL retain consent, validation, submission and job controls.

#### Scenario: Custom form replaces technical schema fields
- **WHEN** a selected installed type declares a packaged creation form
- **THEN** only that form is displayed, with no duplicate generic configuration
- **AND** a valid draft alone does not accept terms or start installation

#### Scenario: Explicit standard-form fallback
- **WHEN** the custom form fails to load or acknowledge its bridge
- **THEN** the administrator can explicitly choose the declarative alternative
- **AND** the failed form is removed rather than displayed concurrently

#### Scenario: Creation bridge rejects context injection
- **WHEN** a non-administrator calls a creation operation, or a caller supplies an existing server identity or nested filesystem/consent context
- **THEN** NaviServer rejects the request before invoking the plugin

#### Scenario: Loader-dependent provider options
- **WHEN** the Java form changes loader or Minecraft version
- **THEN** its plugin supplies applicable Minecraft and loader/build choices
- **AND** stale responses or failed lookups cannot enable creation with old choices
