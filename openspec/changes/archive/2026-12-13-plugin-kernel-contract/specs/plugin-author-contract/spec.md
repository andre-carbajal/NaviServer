# plugin-author-contract — accepted target delta

## Purpose

Language-neutral public contract and official Go author tooling. This capability is part of the planned plugin platform, not a claim of current implementation.

## ADDED Requirements

### Requirement: Official Go SDK and language-neutral author contract

The project SHALL document a language-neutral plugin protocol and provide an official Go SDK, conformance fixtures and versioned package authoring guidance without requiring NaviServer recompilation.

Trace: [RF-024](../../../../../../docs/01-functional/plugins.md); verification: TC-029.

#### Scenario: Go author workflow
- **WHEN** an author implements the published contract with the official Go SDK
- **THEN** the example passes handshake, execution-plan, recovery and package conformance checks

#### Scenario: Other language author
- **WHEN** a plugin in another language satisfies the documented protocol and package contract
- **THEN** the daemon does not reject it solely because its implementation is not Go

#### Scenario: Version compatibility
- **WHEN** an author publishes a new plugin version
- **THEN** compatibility requirements and package metadata are discoverable before activation and an incompatible contract is rejected
