# ⛏️ NaviServer

![GitHub release](https://img.shields.io/github/v/release/andre-carbajal/NaviServer?style=flat-square)
![License](https://img.shields.io/github/license/andre-carbajal/NaviServer?style=flat-square)

NaviServer is a control panel and microkernel daemon for running game servers through versioned plugins and game recipes. It lets you create, configure, start, stop and monitor multiple server instances from one place, bundling a required default plugin for **Minecraft Java** (Vanilla, Paper, Fabric, Forge, NeoForge) and a removable default plugin for **Minecraft Bedrock** (`linux/amd64` Ubuntu 22.04+ and `windows/amd64`, with NetherNet/RakNet and Endstone catalog support).

It is designed for both personal servers and small self-hosted environments. Use the browser dashboard for everyday operations and the CLI for command-line administration or automation.

## What NaviServer does

NaviServer manages the complete lifecycle of each server instance:

- Run a microkernel plugin host (`plugin-sdk` JSON-RPC 2.0) with versioned GitHub plugin package installation, SHA-256 verification and safe activation/rollback, plus a versioned recipe-based game platform.
- Create instances via sandboxed plugin creation screens (`create`, `server`, and `global` UI extensions) with declarative `SchemaForm` settings and multi-protocol TCP/UDP port pool allocation.
- Manage **Minecraft Java** instances (Vanilla, Paper, Fabric, Forge, NeoForge) with automatic loader version resolution and managed Java runtimes.
- Manage **Minecraft Bedrock** instances on `linux/amd64` (Ubuntu 22.04+) with NetherNet/RakNet transport, Endstone release/preview catalog resolution and explicit EULA/MSA consent receipts.
- Start, stop, restart, kill and monitor servers from the Web UI or CLI.
- Follow live server output and send console commands through isolated WebSocket sessions.
- Edit server files, upload/download files and manage icons.
- Install and synchronize addons from supported providers (Java).
- Create, restore, upload and download backups, including automatic backups.
- Track CPU, memory and plugin-declared metrics through the dashboard.
- Manage users, passwords and per-server permissions.
- Share selected servers through public links.

The application has two parts: a background daemon that owns the servers and data, and clients that connect to it. The Web UI is served by the daemon, so a normal installation does not require a separate web server.

## Choose how to run it

| Use case                     | Recommended option                                |
|------------------------------|---------------------------------------------------|
| Local desktop use            | Native installer with the system tray application |
| Headless Linux or macOS host | Native headless service                           |
| Docker host, NAS or homelab  | Docker image or Compose                           |
| Automation and scripts       | `naviserver-cli`                                  |
| Command-line administration | `naviserver-cli`                                  |

Start with the [installation guide](wiki/installation.md). It covers native installers, headless services, Docker, volumes, ports, upgrades and uninstallation. The [wiki home](wiki/home.md) links to configuration and CLI documentation.

## Quick start with Docker

Docker is the quickest way to run NaviServer on a server. The image supports `linux/amd64` and `linux/arm64` and includes the official `minecraft-java` plugin by default; the optional `minecraft-bedrock` plugin (`linux/amd64`) is not pre-bundled (`seed: false`) and can be installed from the Web UI plugins catalog.
The examples use the image published in GitHub Container Registry:
`ghcr.io/andre-carbajal/naviserver`. The equivalent image is also available from Docker Hub as
`anvian/naviserver`.

```bash
docker run -d --name naviserver --restart unless-stopped \
  -p 23008:23008 \
  -v naviserver-data:/data \
  ghcr.io/andre-carbajal/naviserver:latest
```

Open `http://localhost:23008` after the container starts. The `/data` volume contains the database, configuration, secrets, server instances, backups, installed plugins and downloaded runtimes; keep it when replacing or upgrading the container.

For a Compose deployment, use the repository's [`compose.yml`](compose.yml):

```bash
docker compose up -d
```

The Web UI, API and WebSocket use TCP port `23008`. Game server ports are separate and must be published explicitly in Compose or with `docker run`. Keep the server port range away from `23008`; the default range is `25565-25600`.
See the [Docker installation documentation](wiki/installation.md#docker) for secrets, backups, port mappings and version-pinned deployments.

## Native quick start

Download the appropriate asset from [GitHub Releases](https://github.com/andre-carbajal/NaviServer/releases), or use the installation script on Linux/macOS:

```bash
curl -sSL https://raw.githubusercontent.com/andre-carbajal/NaviServer/main/install.sh | sh
```

For detailed native installation, headless service setup and data locations, see the [installation guide](wiki/installation.md).

## CLI administration

NaviServer can also be administered through `naviserver-cli`, which is useful for scripts, automation and remote administration. The CLI covers server lifecycle operations, settings, backups, users, permissions and shell completion.

The [CLI documentation](wiki/cli.md) contains the complete command reference, authentication details, port configuration and shell completion.

## Supported platforms and game adapters

- Native desktop/headless builds: Windows, macOS and Linux.
- Docker images: `linux/amd64` and `linux/arm64`.
- Official plugins:
  - **Minecraft Java** (`minecraft-java`, pre-bundled by default): Vanilla, Paper, Fabric, Forge and NeoForge (all supported platforms).
  - **Minecraft Bedrock** (`minecraft-bedrock`, installable from the UI/plugins catalog): `linux/amd64` (Ubuntu 22.04+ / container runtime) and `windows/amd64`.

## Documentation

- [Installation and Docker](wiki/installation.md)
- [Configuration and environment variables](wiki/configuration.md)
- [CLI reference](wiki/cli.md)
- [Project wiki home](wiki/home.md)
- [Architecture and technical documentation](docs/index.md)

## Contributing and support

Bug reports and feature requests are welcome
through [GitHub Issues](https://github.com/andre-carbajal/NaviServer/issues).
Contributions can be submitted through pull requests. Before reporting an issue, include the NaviServer version, the installation method, relevant logs and the operating system or container architecture.

## License

NaviServer is released under the [MIT License](LICENSE).
