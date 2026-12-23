# Recipe authoring and compatibility guide

This guide documents the local recipe contract implemented on `feature/game-recipes-platform`. It is an author-facing description of the supported subset, not a publisher trust certificate or a claim that a game has been tested.

## Start from the fixtures

- [`minimal-v1.json`](../../internal/recipes/testdata/minimal-v1.json) shows the data-only recipe shape.
- [`provider-v2.json`](../../internal/recipes/testdata/provider-v2.json) shows the optional provider binding.

These are deliberately non-downloadable conformance fixtures: their `.invalid` URLs and placeholder SHA-256 must be replaced before use. There is no public marketplace or signing authority. An administrator imports recipes through the authenticated `POST /recipes` endpoint; import validates and stores an immutable revision but does not itself start a game.

## Supported schema

`schemaVersion` is the recipe format version, independent of plugin manifest `schemaVersion` and plugin JSON-RPC `protocolMajor` (both currently major 1).

| Version | Supported shape |
|---|---|
| Recipe v1 | Identity/version, exact OS/architecture and optional distribution support, capability declarations, bounded configuration schema, required publisher terms, pinned HTTPS archive, allowlisted output files, and executable/argv/environment/endpoints/readiness/stop data. |
| Recipe v2 | The v1 shape plus one optional `provider` object naming a provider package ID and supported version range. V1 remains unchanged and has no provider field. |

The JSON parser rejects unknown or duplicate fields, invalid UTF-8, trailing values, unsupported schema constructs and documents over 256 KiB. Configuration supports the SDK's bounded object/array/string/boolean/number/integer subset with required fields, defaults, enums and numeric/string bounds; credential-valued recipe properties are not supported. Variables in templates must be declared and typed. File paths and the executable path must be safe relative paths. `files[]` create new paths only and reject any output colliding with a file already extracted from the artifact; they are not overlays for modifying vendor defaults. Environment variables cannot override `PATH`, `HOME` or `LD_PRELOAD`; the sole loader exception is the exact value `LD_LIBRARY_PATH="."`, which resolves only from the validated instance working directory for packages that ship native libraries. Other loader paths are rejected.

Artifacts must use HTTPS on port 443, a hostname, no embedded credentials/query/fragment, a supported SHA-256 digest, and `zip` or `tar.gz`. Redirects and resolved IPs are checked before download. Compressed artifacts are capped at 512 MiB; extraction is capped at 10,000 entries and 2 GiB expanded data. Traversal, duplicate output paths, links and special files are rejected. The declarative format has no installer-script, arbitrary shell-hook or container-image field. The core launches the validated executable with separate argv values; it does not pass a shell command string.

## Provider binding in v2

The recipe selects at most one provider (`pluginId`, `versionRange`). The package reciprocally declares a `providerBindings` entry for the exact `recipe.<id>` type, a compatible `recipeVersionRange` and offered capabilities. Offered capabilities must be a subset of the recipe's v2 allowlist; the effective set is their intersection. Missing or incompatible providers remove only optional UI/metrics/add-on behavior and do not disable the recipe engine.

Provider UI and operations continue through the [plugin SDK contract](../../plugin-sdk/README.md): declarations must match the bound type, operation scope and permission; the core rechecks installed plugin version, contribution/resource identity, recipe ID/version/digest, capability and caller permission on every bridge request. A provider cannot own the recipe execution plan, game process, or direct lifecycle authority.

## Compatibility and trust

- Recipe `(id, version)` is immutable and pinned by content digest. Importing different content under the same pair conflicts; a new revision gets a new version. Instances do not follow catalog changes.
- Unknown schema fields fail closed. Do not assume new SDK, recipe or UI fields are understood by an older daemon. Keep recipe schema evolution explicit and preserve plugin SDK/RPC major 1 compatibility for additive provider metadata.
- The administrator is responsible for review and import. SHA-256 detects artifact mismatch; it does not authenticate its publisher. The artifact's executable code runs with NaviServer's daemon account permissions. Plugins are trusted code, not sandboxed.
- Terms metadata is shown for the exact immutable revision; the user must explicitly accept every required term before artifact download. The daemon does not fetch or interpret the terms page.
- Passwords, API tokens and other secret inputs are out of scope until a separately designed encrypted secret store exists. Do not put credentials in the recipe, artifact URL, configuration example or support log.

## Converting Pelican and Pterodactyl Eggs to Game Recipe v2 drafts

NaviServer includes an assisted converter (`internal/recipes/egg_converter.go`) that translates community **Pelican (`PLCN_v3` YAML or JSON)** and **Pterodactyl (`PTDL_v1` / `PTDL_v2` JSON)** Eggs into **Game Recipe v2** drafts so authors do not have to hand-author boilerplate schema and variables from scratch.

### Using the CLI (offline) or HTTP API / Web UI

1. **Offline CLI** (no running daemon required):
   ```bash
   # Convert a Pelican YAML or Pterodactyl JSON Egg and print warnings + Game Recipe v2 JSON
   naviserver-cli recipe import-egg ./egg-paper.yaml --out ./paper-recipe.json

   # Validate the edited Game Recipe v2 file locally before importing
   naviserver-cli recipe validate ./paper-recipe.json
   ```
2. **Admin HTTP API (`POST /recipes/import-egg`)** or **Web UI (Import Pelican/Pterodactyl Egg)**:
   ```bash
   curl -X POST -H "Authorization: Bearer nvs_<admin-key>" \
     -H "Content-Type: application/json" \
     -d '{"format":"yaml","content":"..."}' \
     http://localhost:23008/recipes/import-egg
   ```
   The response returns `{ "recipe": <GameRecipe v2>, "warnings": [...], "converted_fields": [...] }`. Converting an Egg produces a draft only; it does **not** automatically register the recipe in the catalog or download any files.

### What is mapped automatically

- Identity and metadata: `name`, `author`, `description`.
- Variables: Egg environment variables are translated into bounded JSON Schema `properties` with default values and types.
- Runtime hints: startup command / argv draft, stop signal or console stop command, readiness markers, and default server port.

### Data-only security boundary (`script_install` and `docker_images`)

NaviServer Game Recipes are strictly **declarative and data-only**:

- **`script_install` is never executed or embedded**: Pelican and Pterodactyl Eggs commonly include arbitrary bash installation scripts (`scripts.installation.script`) designed to run inside disposable build containers with root package-manager access. Executing untrusted shell scripts directly on a NaviServer host would break the declarative artifact boundary and expose the daemon account to arbitrary code execution. Whenever `script_install` is present, the converter omits it completely and emits an explicit, actionable entry in `warnings`.
- **`docker_images` are not executed**: Because container execution (Fase 3 / G-03) is deferred / on hold, `docker_images` entries are omitted from execution and reported in `warnings`.
- **Author follow-up before import**: Review every item in `warnings`, replace placeholder artifact fields with an explicit pinned HTTPS `zip` or `tar.gz` archive URL + SHA-256 digest, verify the relative `executable` and `argv` entries, validate locally with `naviserver-cli recipe validate <file.json>`, and then import the reviewed revision via `POST /recipes`.

## Update and removal behavior

Publishing a recipe change means importing a new immutable version/digest; existing instances stay pinned. In this implementation, changing a recipe server's version through the generic server-version endpoint is rejected (HTTP 409), and there is no recipe revision delete endpoint. Do not edit a stored revision or manually remove a revision referenced by a server. A stopped, explicit instance-update workflow and unreferenced-revision garbage collection require separate implementation and acceptance; they are not implied by adding a new catalog entry.

Provider package updates are separate from recipe updates and use the plugin platform's stopped-instance/lifecycle rules. Removal is blocked while associated server records remain. Preserve world data when changing package state; package removal is not permission to delete server folders.

## Local verification and acceptance limits

Use `go test ./internal/recipes ./internal/plugins ./internal/runner` for parser, registry, provider and execution-plan contract fixtures. The current broader test, race, vet, Web and Linux/amd64 packaging outcomes are recorded in [game-platform quality evidence](../04-quality-operations/game-platform.md) and [OpenSpec activities](../../openspec/changes/archive/2026-12-13-recipe-based-game-platform/tasks.md).

The recorded fixtures use fake executables and non-downloadable sample URLs. They verify local contracts, rejection paths, permission boundaries, idempotency, crash recovery and backup preservation. A separate authorized BDS 1.26.52.3 run validated real artifact provisioning, process startup, console access and stop inside a disposable Ubuntu 22.04 container; the owner confirmed client join/gameplay, a block change, and reconnection with that change preserved after an authorized stop/start. Exact revision/digest details and the observed NetherNet transport issue are recorded in [quality evidence](../04-quality-operations/game-platform.md). OpenSpec 2.6 is complete based on this owner report; no independent client trace or block screenshot was captured. Windows/macOS, production deployment, and acceptance of the separate Bedrock plugin package remain unverified. No external recipe or package was published in this work.
