# Changelog

- Remove optional game-node support from the daemon, API/CLI/SDK, build artifacts, and web UI. The legacy `node_control` config key is removed on next config load; legacy database tables are retained but inert. Before using a formerly node-assigned server, decommission its external agent and manually migrate its world to the local server directory; no remote data transfer is performed.
- Development tooling:
    - Upgrade the web project to TypeScript 7.0.2
    - Temporarily disable TypeScript-aware ESLint rules until the tooling supports TypeScript 7
