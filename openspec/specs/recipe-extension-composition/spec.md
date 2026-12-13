# recipe-extension-composition Specification

## Purpose

Compose optional trusted providers and isolated panel contributions around recipe-backed types without creating a second extension framework.

## Requirements

### Requirement: Reciprocal provider binding

References: RF-102, RF-100.

Recipe-backed types SHALL reuse the plugin/type contract integrated on the local feature branch. Recipe v1 SHALL remain unchanged. Recipe v2 MAY name one optional provider package and compatible provider-version range. A package SHALL reciprocally bind the exact `recipe.<id>` type and a compatible recipe-version range.

#### Scenario: Recipe only

- **WHEN** an administrator creates a simple type with no custom extension
- **THEN** core-generated schema UI and the generic provider complete its supported lifecycle without a game-specific extension

#### Scenario: Provider-only package

- **WHEN** a trusted package exists only to augment a recipe-backed type
- **THEN** it may omit package-owned game types while reciprocally declaring the exact `recipe.<id>` binding, compatible recipe-version range and provider-only capabilities

### Requirement: Core execution authority

References: RF-102.

The core recipe engine SHALL remain the sole execution-plan producer. A provider MUST NOT replace the plan, executable, endpoints, process handle or lifecycle authority.

#### Scenario: Conflicting authority

- **WHEN** two packages claim the same type ID or an incompatible provider binding
- **THEN** activation is refused instead of selecting an arbitrary plan producer

### Requirement: Optional provider resolution

References: RF-102.

The registry SHALL omit a provider binding when the package is absent or its compatibility range or capability declaration does not match the recipe.

#### Scenario: Optional provider absent or incompatible

- **WHEN** a recipe has no installed provider, or the package ID, package version, recipe version or capability declarations do not reciprocally match
- **THEN** the recipe remains usable through the core engine and the provider-specific UI/capabilities are not advertised or callable

### Requirement: Capability-limited optional UI

References: RF-102, RN-103, RNF-100.

Panel contributions SHALL be bound to the exact compatible type and declare any required optional capabilities. The core SHALL expose only the intersection of recipe-allowed and provider-declared capabilities.

#### Scenario: Optional screen incompatible

- **WHEN** a recipe does not allow a players/addons/metric capability, or the bound provider does not declare it
- **THEN** the incompatible UI is omitted without disabling common services or fabricating metric values

### Requirement: Validated extension bridge

References: RF-102, RNF-100.

Contributions SHALL retain the existing isolated iframe, CSP, authorized bridge, and full plugin/version/contribution/resource identity. Recipe-backed operations SHALL validate the server's immutable recipe ID/version/digest pin. Core authorization SHALL apply regardless of tags or UI visibility.

#### Scenario: Contribution switch

- **WHEN** plugin version, contribution/resource identity or the recipe pin changes while old HTML or messages are pending
- **THEN** stale content cannot obtain the new bridge context or invoke operations

#### Scenario: Forged or denied operation

- **WHEN** a user invokes undeclared methods or another server/job through HTTP, WS or the extension bridge
- **THEN** core refuses access before opening a stream or changing state and does not expose credentials

### Requirement: Explicit execution trust and addon distinction

References: RF-102, RNF-100.

Installation SHALL disclose that provider processes, scripts, artifacts and images execute trusted code; separate processes and digests SHALL NOT be presented as a sandbox or publisher authenticity. Game-native addons SHALL NOT receive panel extension privileges by being installed into a game.

#### Scenario: Trusted package import

- **WHEN** an administrator imports executable provider/script content
- **THEN** execution trust and compatibility are shown explicitly before activation and secrets are redacted from logs/public configuration

#### Scenario: Game addon installed

- **WHEN** a mod or game plugin is installed using a game-specific addon flow
- **THEN** it remains game-loaded content and does not register privileged panel operations
