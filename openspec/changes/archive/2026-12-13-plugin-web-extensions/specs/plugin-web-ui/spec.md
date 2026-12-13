# plugin-web-ui — accepted target delta

## Purpose

Declarative settings, capability-driven UI and packaged global/server screens. This capability is part of the planned plugin platform, not a claim of current implementation.

## ADDED Requirements

### Requirement: Declared game configuration

Plugins SHALL declare their configuration needs and validation so NaviServer can present game-specific settings without universal Java/RAM/loader fields and enforce validation on the backend.

Trace: [RF-017](../../../../../../docs/01-functional/plugins.md); verification: TC-021.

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

Trace: [RF-022](../../../../../../docs/01-functional/plugins.md); verification: TC-027, TC-025.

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

### Requirement: Executable plugin creation screens

An executable plugin-owned type SHALL be creatable only when its manifest has
exactly one matching `scope: create` contribution. Its
`types[].configuration` schema SHALL remain the backend validation contract,
not a UI fallback. A legacy type without a screen SHALL remain
loadable/manageable but SHALL NOT create new servers.

#### Scenario: Declared plugin screen is authoritative
- **WHEN** an administrator selects an executable plugin type with a matching packaged `create` contribution
- **THEN** only that screen is displayed, without generic schema fields or an alternate-form toggle
- **AND** its draft is validated against the type schema by the core
- **AND** a valid draft alone does not accept terms or start installation

#### Scenario: Legacy plugin has no creation screen
- **WHEN** an installed plugin type has no matching `create` contribution
- **THEN** its existing servers remain manageable
- **AND** new server creation for that type is unavailable with no schema-generated fallback
- **AND** direct create API requests are rejected before invoking the plugin or provisioning

#### Scenario: Declarative recipe retains schema form
- **WHEN** an administrator selects a declarative recipe type with no bound provider creation contribution
- **THEN** NaviServer renders its schema-generated form independently of plugin creation-contribution lookup

#### Scenario: Optional recipe-provider screen remains optional
- **WHEN** a recipe has an explicitly bound provider creation contribution
- **THEN** NaviServer may render that declared contribution under the existing provider-binding and authorization checks
- **AND** a recipe without such a contribution keeps its declarative schema form

### Requirement: Core-owned creation controls

Creation operations SHALL be admin-authorized. The core SHALL own consent,
final schema validation, submission and provisioning-job controls.

#### Scenario: Custom-screen draft does not start installation
- **WHEN** a custom screen submits a valid draft
- **THEN** its draft is validated against the executable type's configuration schema
- **AND** the draft alone does not accept terms or start installation

#### Scenario: Creation bridge rejects context injection
- **WHEN** a non-administrator calls a creation operation, or a caller supplies an existing server identity or nested filesystem/consent context
- **THEN** NaviServer rejects the request before invoking the plugin

#### Scenario: Declared custom form fails
- **WHEN** a declared creation screen fails to load or acknowledge its bridge
- **THEN** creation remains disabled and the screen error can be retried
- **AND** NaviServer does not switch to schema-generated fields

#### Scenario: Type or contribution lookup fails
- **WHEN** the client cannot successfully resolve the selected executable plugin's type and creation contribution
- **THEN** creation remains unavailable instead of treating a failed lookup as a legacy plugin with no screen

#### Scenario: Native theme styling is inherited without expanding trust
- **WHEN** NaviServer renders any packaged global, server or creation screen
- **THEN** it injects its native theme CSS before the plugin document and styles
- **AND** plugin CSS may override the low-specificity visual defaults
- **AND** the opaque iframe, CSP, sandbox and bridge permissions remain unchanged

#### Scenario: Loader-dependent provider options
- **WHEN** the Java form changes loader or Minecraft version
- **THEN** its plugin supplies applicable Minecraft and loader/build choices
- **AND** stale responses or failed lookups cannot enable creation with old choices
