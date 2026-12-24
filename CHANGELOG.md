# Changelog

- Introduce the microkernel plugin platform (`plugin-sdk`, bidirectional Content-Length JSON-RPC 2.0 host supervision, versioned GitHub package management with SHA-256 verification and activation rollback) and recipe-based game platform (`game-recipes` registry, explicit terms receipts, and local execution).
- Bundle required default **Minecraft Java** (Vanilla, Paper, Fabric, Forge, NeoForge with per-loader icons and Paper alpha-only fallback handling) and removable default **Minecraft Bedrock** (`linux/amd64` Ubuntu 22.04+ and `windows/amd64`, NetherNet/RakNet, Endstone release/preview catalog) plugin adapters across `.deb`, macOS `.app`/`.pkg`/ZIP, Windows installer, and Docker builds.
- Add sandboxed `srcdoc` plugin UI extensions (`create`, `server`, `global`) with native theme injection, tokenized dynamic iframe auto-sizing, declarative `SchemaForm` settings, shared multi-protocol TCP/UDP global port pool allocation, and unified `ServerDetailShell` controls (`Restart`, `Kill`, `Share`, modal delete confirmation, command history, and WebSocket command-session isolation).
- Remove optional game-node support from the daemon, API/CLI/SDK, build artifacts, and web UI. The legacy `node_control` config key is removed on next config load; legacy database tables are retained but inert. Before using a formerly node-assigned server, decommission its external agent and manually migrate its world to the local server directory; no remote data transfer is performed.
- Remove the interactive CLI TUI and its Bubble Tea, Bubbles, and Lip Gloss dependencies; the non-interactive `naviserver-cli` commands remain available. Use the browser UI for interactive administration.
- Development tooling:
    - Upgrade the web project to TypeScript 7.0.2
    - Temporarily disable TypeScript-aware ESLint rules until the tooling supports TypeScript 7
