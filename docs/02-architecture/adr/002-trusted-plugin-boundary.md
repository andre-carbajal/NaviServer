# ADR-002 — Treat installed plugins as trusted daemon-level code

- **Status:** Accepted (target; not implemented).
- **Date:** 2026-10-04.
- **Source:** Owner explicitly permits command execution and file access with daemon permissions.

## Context and decision drivers

Third-party integrations need game downloads, runtime setup and host file/command access. The owner accepts trusted executable plugins rather than a restricted runtime.

## Considered options

1. Restricted declarative manifests: easier to constrain but insufficient for arbitrary integrations/screens.
2. Sandboxed code with permission negotiation: stronger isolation and substantial platform-specific work, not selected.
3. Trusted code running with daemon permissions: accepted trust model.

## Decision

Installed backend plugins execute with daemon permissions. Separate processes provide failure separation, not protection from malicious code. Installation is an administrator trust decision; publication on GitHub is not a security endorsement. Keep existing caller authentication and server authorization for core/API/UI operations.

## Consequences

A malicious plugin can read/write accessible files, execute commands or access daemon-readable secrets. UI or archive checks cannot contain trusted backend code. Warn administrators before installation; avoid secret logging and validate package identity/archive paths. Do not claim capability declarations are a sandbox.

## Revisit when

The owner requires untrusted author execution, marketplace moderation, independent permission isolation or a broader deployment threat model.

## Related

[Plugin context](../../00-context/plugins.md), [architecture](../plugins.md), [ADR-003](003-versioned-packages-and-lifecycle.md).
