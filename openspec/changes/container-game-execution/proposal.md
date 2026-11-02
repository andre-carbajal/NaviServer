# Optional container game execution

## Why

Running the entire NaviServer daemon in Compose does not isolate each game. An optional executor can provide per-game containers and enforceable limits while keeping recipe/provider responsibilities separate.

## What Changes

Introduce core-owned installer/game container lifecycle, immutable image selection, endpoint/volume/resource validation and restart reconciliation. Native execution remains supported.

## Capabilities

### New Capabilities

- `container-executor`: individually owned game execution with persistent data and verified isolation/limits (RF-105, RNF-102).

### Modified Capabilities

None; depends on accepted normalized plan behavior from `recipe-based-game-platform`.

## Impact

[Requirements](../../../docs/01-functional/game-platform.md), [design](../../../docs/02-architecture/game-platform.md), TC-105 in [quality](../../../docs/04-quality-operations/game-platform.md). Affects executor/backend schema, security/configuration, files/stats/console, backup metadata, packaging and integration fixtures.

The owner approved **local code and test work only** on 2026-10-25 (America/Lima), with rootless Podman on Linux/amd64 as the candidate tuple. Recipe-path client connection/world persistence was later accepted by owner report under recipe task 2.6; that does not verify container-backend runtime support or authorize running against the live BDS service, deployment, promotion or publication. Container runtime acceptance remains gated by TC-105. The code uses the local Podman CLI rather than a Docker API/socket. Non-goals: mounting a runtime socket, privileged game containers, mandatory Linux-only deployment or live server conversion.
