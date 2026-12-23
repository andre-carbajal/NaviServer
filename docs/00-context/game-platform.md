# Recipe-based game platform — context

## Status and scope

**v3 platform capabilities implemented (Fases 1, 2, 4, and 5); container execution (Fase 3 / G-03) deferred / on hold.** Across the v3 series, NaviServer has implemented granular 11-permission RBAC, TOTP 2FA, session revocation, `nvs_` personal API keys, rate limiting, and `ActivityLog` audit trails (Fase 1); cron schedules, online/S3 backups, and HMAC/Discord webhooks (Fase 2); user SSH keys, an embedded SFTP-only server, and pluggable tunnel providers (`cloudflared`, `playit`, `frp`) (Fase 4); and an embedded OpenAPI 3.1 specification (`/api/openapi.yaml`, `/api/docs`), server metrics history, an assisted data-only Pelican/Pterodactyl Egg-to-Game-Recipe v2 converter (`POST /recipes/import-egg` and `naviserver-cli recipe import-egg`), Go SDK/CLI parity, Web UI internationalization (`en`/`es`), and `dark`/`light`/`system` theme switching (Fase 5).

Containerized game execution (rootless Podman/Docker, Fase 3 / G-03) remains **deferred / on hold** by project decision and is **not runtime-accepted**. For the separate temporary recipe-path BDS run, the owner previously confirmed reconnecting after restart and that world changes persisted; this is owner-reported evidence, not an independent client trace. Audience: maintainers, operators and community recipe/extension authors. Existing product scope remains personal/small self-hosted LAN/VPN installations; no SaaS, HA or workload target is assumed. English paths/content preserve this repository's documentation convention.

Source: the owner's supplied Pterodactyl architecture summary (2026-10-12) and request to adapt it to NaviServer using DocTrail and OpenSpec. The summary is design input, not a runtime compatibility certificate or a live upstream audit. NaviServer should borrow the separation of **control plane, execution, recipes and extensions**, not replace Go/React/SQLite with Pterodactyl's stack.

## Evidence baseline and branch reconciliation

| Basis | Assessment | Confidence | Finding |
|---|---|---|---|
| OBSERVED | GOOD | high | `main` at `58eaf9b5ed0a` has Go HTTP/WS, React, CLI, SQLite, supervision, files and backup engines to reuse. |
| OBSERVED | WARNING | high | Main still embeds Java/Minecraft assumptions in creation, launch, stop, player queries and restore. |
| OBSERVED | GOOD | high | `main` at `58eaf9b5ed0a` remains the base for local branch `feature/game-recipes-platform`. The worktree contains a local no-commit merge of `feat/plugin-platform` at `185feff25c2d`; `main` and remotes were not changed. |
| OBSERVED | WARNING | high | The two branches independently changed 12 paths. All merge conflicts were reconciled, retaining newer main folder-rename, responsive-layout and API behavior while adding plugin contracts; Go tests (279 across 27 packages) and Web tests (82 across 21 files) passed. This is local source/test evidence, not game acceptance. |
| DOCUMENTED | WARNING | high | The plugin source includes `internal/plugins`, `plugin-sdk`, Java/Bedrock adapters, isolated creation UI and five OpenSpec changes. Those five changes still contain unchecked work; historical evidence is not fresh runtime acceptance. |
| INFERRED | GOOD | medium | Reusing the plugin contracts via a local merge is the selected smallest route for this feature branch; no public/private remote is needed for the requested local work. The merge remains uncommitted and must not be treated as a completed or published integration. |
| OWNER DECISION | APPROVED, LOCAL CODE ONLY | high | G-03 implementation may proceed on this branch with rootless Podman Linux/amd64. This does not authorize running Podman against the live BDS instance, deployment, enrollment, promotion, or a support claim. |
| UNVERIFIED | DECISION NEEDED | high | Actual binaries, game connections, restores and container limits need acceptance evidence. |

The local merge is a working-tree integration only; no merge commit, push or promotion is authorized. Preserve the plugin branch's five OpenSpec changes and their IDs/status. Do not duplicate its `plugin-kernel-contract`, `plugin-package-management`, `plugin-web-extensions`, `minecraft-java-plugin-migration` or `minecraft-bedrock-plugin` changes. This proposal uses different capability names and IDs starting at 100 to avoid their existing registers.

## Source capability disposition

| Supplied capability | Disposition in NaviServer | Requirements |
|---|---|---|
| Panel administration and user permissions | Preserve current core, not a Laravel rewrite | RF-103, RNF-100 |
| Wings-style execution boundary | Local executor owns the game lifecycle | RF-101 |
| Eggs: images/install/start/variables/config/readiness/stop | Recipe schema with restricted built-in steps; container image optional in native mode | RF-100, RF-101, RF-105 |
| Community game recipes and images | Versioned recipe imports; images only in the gated container phase | RF-100, RF-105 |
| Game-native mods/plugins | Keep game-owned loading and existing add-on flows; not a panel extension | RF-102 |
| Extension manifest, routes, permissions and settings | Reuse/audit plugin branch contracts; no parallel framework | RF-102, RNF-100 |
| Extension screens/slots/hooks/replacements | Reuse screens/forms now; general slots/hooks/replacements are FUTURE, not required for recipe support | RF-102 |
| Shared React/import maps | NOT RECOMMENDED initially: retain the branch's isolated iframe/bridge model, not native shared modules | RNF-100 |
| Egg tags/features filtering | Capability-based UI binding; tags descriptive only, never authorization | RF-102 |
| Native PHP providers/migrations | OUT OF SCOPE: Go daemon and versioned process protocol; extensions do not own core DB migrations | RNF-100 |
| Trust, install failure and rollback | Explicit executable trust, immutable revisions, staged activation and recovery | RF-104, RNF-101 |

## Constraints and pending decisions

Preserve existing IDs, folders, worlds, permissions, public links and backup associations. Preserve the plugin branch's documented rules: trusted backend processes, core-owned game lifecycle, Java default/removable only when unused, manual plugin updates by default, stopped-only updates, and **backups only when STOPPED with no live process**. Reconciling the branch must verify those claims rather than treating them as main behavior.

- **G-01**: plugin-platform source audit and local integration strategy are complete for this branch; see OpenSpec tasks 1.1–1.2. This does not mark the five plugin changes complete or accept their runtime behavior.
- **G-02 — resolved from the existing owner decision (2026-10-04):** Minecraft Bedrock is the first additional type. The current official download page offers the dedicated server for free, requires Ubuntu 22.04 LTS+ on Linux (other Linux distributions unsupported) or Windows 10 15063+/Windows Server 2016+, and identifies 64-bit Windows/Ubuntu as the supported baseline. This establishes no ARM support. The EULA prohibits redistributing Minecraft software/content or implying official approval. Fetch the artifact from the official source only after explicit operator consent; do not package or mirror it. Bedrock remains a game-specific adapter candidate, not proof every provider fits a declarative recipe. Sources: [official BDS download](https://www.minecraft.net/en-us/download/server/bedrock), [Minecraft EULA](https://www.minecraft.net/en-us/eula).
- **G-03 — local-code scope approved; runtime acceptance remains pending (2026-10-25, America/Lima):** the owner authorized code and local tests only for a rootless Podman executor on Linux/amd64. The candidate preflight requires Podman >=5.8.9, rootless mode, cgroups v2 with CPU/memory/PID controllers, netavark, and an available OCI runtime. The executor uses the local Podman CLI (`--remote=false`), one core-managed `/srv` bind mount, non-root container UID/GID, dropped capabilities, `no-new-privileges`, read-only root filesystem, bounded tmpfs, and explicit CPU/memory/PID limits. It does not use Docker API/socket, privileged mode, arbitrary host mounts, or automatic data-volume deletion. These are configured/code-level controls, not runtime evidence or a claim of isolation from malicious game images. On 2026-10-26 the owner chose to retain wildcard host-port binding without an administrator bind-IP setting; this resolves the configuration choice but not reachability or LAN/VPN isolation. Published ports bind all host interfaces, and installer disk usage has no enforced quota, so do not claim LAN/VPN-only exposure, multi-tenant safety, or runtime support until effective network/storage controls and TC-105 are verified. The current client/game/persistence acceptance gate remains open.
- Capacity, recovery-time and throughput targets: **TBD**, to be set from actual requirements, not invented here.

[Requirements](../01-functional/game-platform.md) · [Architecture](../02-architecture/game-platform.md) · [Quality](../04-quality-operations/game-platform.md) · [OpenSpec](../../openspec/README.md)
