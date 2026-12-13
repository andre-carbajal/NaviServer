# ADR-001 — Use a microkernel with core-owned game processes

- **Status:** Accepted (target; not implemented).
- **Date:** 2026-10-04.
- **Source:** Owner-confirmed architecture and supervision decisions.

## Context and decision drivers

Current loaders/runner strategies assume Java/Minecraft. Public plugins must add non-Java games, support different languages and fail independently without stopping games.

## Considered options

1. Keep a compiled-in loader switch: simpler, but requires rebuilding NaviServer for external integrations.
2. Load native Go plugins in-process: tighter coupling and weaker failure separation; does not satisfy the language-neutral target.
3. Microkernel with external plugin processes and core-owned game supervision: accepted direction.

## Decision

Use separate plugin processes around a core that owns game handles, lifecycle, state and logs. Plugins supply game-specific installation/configuration/execution plans and optional adapters. Plugin failure does not terminate games; recover the connection/context without replaying launch. Microkernel does not imply independently deployed microservices.

## Consequences

Enables independent packages and language-neutral contracts, but adds protocol versioning, process lifecycle, reconciliation and author tooling. Stop/control instructions must remain usable in the core during plugin failure. Plugin availability is separate from game status. Daemon restart survival is not promised.

## Revisit when

An integration cannot express execution with core-owned supervision, protocol overhead is measured to be problematic, or recovery tests expose indispensable plugin ownership of a game resource.

## Related

[Architecture and decision gates](../plugins.md), [kernel change](../../../openspec/changes/archive/2026-12-13-plugin-kernel-contract/design.md), [ADR-002](002-trusted-plugin-boundary.md).
