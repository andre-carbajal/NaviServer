# Changelog

- Remove optional game-node support from the daemon, API/CLI/SDK, build artifacts, and web UI. The legacy `node_control` config key is removed on next config load; legacy database tables are retained but inert. Before using a formerly node-assigned server, decommission its external agent and manually migrate its world to the local server directory; no remote data transfer is performed.
- Remove the interactive CLI TUI and its Bubble Tea, Bubbles, and Lip Gloss dependencies; the non-interactive `naviserver-cli` commands remain available. Use the browser UI for interactive administration.
- Development tooling:
    - Upgrade the web project to TypeScript 7.0.2
    - Temporarily disable TypeScript-aware ESLint rules until the tooling supports TypeScript 7
