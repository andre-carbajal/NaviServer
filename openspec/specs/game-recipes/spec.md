# game-recipes Specification

## Purpose

Versioned game recipes provide a bounded declarative route to new game types without requiring one executable extension per game.

## Requirements

### Requirement: Validated recipe imports

References: RF-100, RNF-100, RNF-102.

The system SHALL validate recipe schema/version, identity, platform, typed variables, required bounded publisher terms, endpoints, installation/configuration operations and required capabilities before activating a recipe. It SHALL reject unsupported constructs rather than execute arbitrary user-generated shell commands.

#### Scenario: Supported recipe

- **WHEN** an administrator imports a compatible revision using supported declarative operations
- **THEN** the existing type registry exposes its schema and capabilities without a new per-recipe binary

#### Scenario: Invalid or unsafe input

- **WHEN** an import has invalid variable references, unsafe paths, archive traversal/symlinks, unbounded extraction, forbidden URLs/redirects or unsupported execution options
- **THEN** activation is rejected before execution and a specific redacted error is returned

#### Scenario: Missing or unsafe terms metadata

- **WHEN** a recipe omits terms, declares duplicate/invalid term IDs, or supplies an unsafe terms URL
- **THEN** import is rejected and the recipe cannot be used to download an artifact

#### Scenario: Wrong host

- **WHEN** a selected recipe or provider lacks support for the target OS/architecture/backend
- **THEN** preflight refuses provisioning without downloading or launching game artifacts

### Requirement: Immutable revisions and instance pins

References: RF-100, RF-104, RN-101.

The system SHALL identify each recipe revision by ID, version and content digest and persist its pin on each instance. It MUST NOT modify an existing revision or implicitly move instances when the catalog changes.

#### Scenario: Catalog update

- **WHEN** a newer recipe revision is imported
- **THEN** existing instances retain the old pin until an explicit compatible stopped update

#### Scenario: Conflicting revision

- **WHEN** the same ID/version is imported with different content
- **THEN** the import is rejected as a conflict rather than overwriting the installed revision

#### Scenario: Referenced revision removal

- **WHEN** any instance references a recipe revision
- **THEN** removing that revision is blocked regardless of whether the instance is stopped

### Requirement: Authorized recoverable activation

References: RF-104, RNF-101, RN-104.

The system SHALL require explicit authorized revision application, STOPPED state and no live execution handle. It SHALL stage changes and record recovery state across filesystem and database boundaries without claiming a single atomic transaction.

#### Scenario: Update running instance

- **WHEN** an administrator requests a revision change while the game is live or state is uncertain
- **THEN** activation is refused and the game is not stopped automatically

#### Scenario: Interrupted activation

- **WHEN** validation, cancellation or a crash interrupts a staged revision change
- **THEN** the previous usable revision/data remains recoverable and only operation-owned temporary resources are eligible for cleanup

#### Scenario: Retry identified request

- **WHEN** the same operation ID and payload is submitted again after timeout
- **THEN** the existing operation/outcome is returned without repeating installation; a different payload with that ID is rejected
