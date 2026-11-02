# Plugin platform — context and accepted scope

## Status, source and audience

**ACCEPTED TARGET; IMPLEMENTATION UNDER VERIFICATION.** Source: product-owner discussion and approval on 2026-10-04. This feature documentation extends the existing [context](index.md), not the entire project review. Readers are maintainers, administrators and external plugin authors. The owner subsequently authorized implementation. [Implementation evidence](../04-quality-operations/plugin-implementation-evidence.md) distinguishes implemented fixtures from real-game acceptance still pending.

A **NaviServer plugin** adds a game-server type and optional integrations to the management platform. It is not a mod or plugin loaded inside a game. A game without mod support can therefore be managed by NaviServer. The public plugin ecosystem does not change the daemon's small self-hosted LAN/VPN deployment scope or imply hosted SaaS, clustering or high availability.

## Accepted capabilities

- Each plugin owns game-specific download, installation, import, configuration, runtime requirements and execution/stop descriptions. The daemon launches and supervises the game, owns its logs and tracks its actual state.
- A manifest declares supported operating systems/architectures, compatibility and capabilities. Unsupported installations are rejected; unsupported functionality is hidden, not displayed as unavailable. Dependency runtimes are supplied/prepared through the plugin's flow, not an unconditional Java path.
- Core services provide CPU/RAM/disk statistics, console, files and backup compression/scheduling/retention. Plugins may adapt console/files behavior, supply extra metrics/integrations and declare backup selections and pre/post actions.
- Each executable plugin type requires a matching packaged creation screen to create new servers; its declarative configuration schema remains the backend validation contract, not a UI fallback. A legacy plugin without a screen may still load and manage existing servers, but cannot create new ones. Recipe creation retains its declarative schema flow and existing explicitly bound optional provider contribution; no provider screen becomes mandatory for recipes. Additional global pages and server tabs are optional; no game is required to implement players, mods or add-ons.
- Administrators install versioned packages by GitHub repository URL without recompiling NaviServer. Restarting the daemon is acceptable if necessary; this does not authorize restarting games automatically for plugin updates.
- Plugins can be removed only after their associated server records are removed. Manual and configurable automatic updates wait until every associated server is stopped.
- Plugins are trusted code with daemon-level command/file access. Separate processes improve failure boundaries, not security isolation. Go is officially supported; other languages can implement the public contract.
- When a plugin crashes, game servers keep running and NaviServer attempts to reconnect/recover plugin context without duplicate game launches. Daemon crash/restart recovery is a separate problem.
- Minecraft Java becomes the installed-by-default plugin. Existing instances migrate without recreation or file moves. It is removable once no associated instances remain.
- Minecraft Bedrock is the first additional plugin used to validate non-Java execution and the reusable platform.

## Disposition of remaining ideas

| Idea | Disposition | Reason / reference |
|---|---|---|
| Terraria and Hytale adapters | FUTURE | Preserve as examples; not deliverables in these five changes. |
| Other runtimes and Docker-managed games | ACCEPTED extensibility; concrete adapters PENDING | Execution is plugin-specific, but external process/container ownership must preserve core supervision; do not promise a Docker adapter in v1. |
| Authentication, licenses and credentials for downloads | ACCEPTED extension point; universal mechanism PENDING | Individual providers must be investigated; never silently accept terms or log credentials. |
| Plugin enable/disable switch | PROPOSED, not separately accepted | User accepted install/remove/update; do not silently add disabling semantics. |
| Recovery across daemon restarts | OUT OF SCOPE for plugin-failure guarantee | Current shutdown stops games; recovery would need an independent design and acceptance. |
| Automatic updates on fresh installations | IMPLEMENTED DEFAULT: opt-in | Manual operation is the default; configured automatic updates remain stopped-only. See implementation evidence. |
| Catalog/marketplace, signature authority, sandbox | FUTURE / not committed | GitHub URL installation and trusted code are the accepted scope. |

## Navigation and delivery boundary

- [Requirements and traceability](../01-functional/plugins.md) — accepted behavior and source coverage.
- [Architecture and contracts](../02-architecture/plugins.md) — evidence, boundaries, recommendations and decision gates.
- [Verification and operations](../04-quality-operations/plugins.md) — planned checks and operational failure cases.
- [OpenSpec preparation](../../openspec/README.md) — five dependent changes; the sole task source, not a duplicate roadmap.

The initial documentation delivery established coverage, navigation and structurally valid specifications. The implementation pass adds source and fixture verification; real Java/Bedrock and production browser acceptance remain separate gates.
