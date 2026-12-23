Welcome to the NaviServer wiki.

This section centralizes documentation to install, configure, and operate NaviServer from the browser and CLI.

# Quick navigation

- [Installation](installation.md)
- [Configuration](configuration.md) — daemon settings, RBAC/2FA/API keys, S3 backups, embedded SFTP, tunnels, UI language & themes, and `/api/docs`
- [CLI](cli.md) — `naviserver-cli` reference (`server`, `backup`, `audit`, `schedule`, `webhook`, `tunnel`, `recipe`, `settings`, `user`) and SFTP/API scripting

# Recommended starting path

1. Review [Installation](installation.md).
2. Configure daemon, security, storage, remote access, and UI language (`EN`/`ES`) or theme (`Dark`/`Light`/`System`) preferences in [Configuration](configuration.md).
3. Run command-line operations from [CLI](cli.md) or browse the embedded OpenAPI 3.1 API reference at `http://<host>:23008/api/docs` (raw spec at `/api/openapi.yaml`).
