# Design — declarative configuration and packaged screens

## Context

Requires [kernel](../2026-12-13-plugin-kernel-contract/design.md) and [management](../2026-12-13-plugin-package-management/design.md) contracts. Existing React/Vite routes, dashboard, creation/settings and server detail contain Minecraft-specific fields and panels. The new feature uses the existing shell/auth context and API, not a separate hosted frontend.

## Goals / Non-Goals

**Goals:** plugin-owned creation screens for executable plugin types, declarative recipe forms, typed settings; capability-driven common UI; management of plugin inventory/policy; optional global pages and server tabs that ship with plugin packages; plugin metrics/integrations.

**Non-goals:** redesign the entire interface, change existing permissions, load unversioned remote scripts, implement every external author screen or remove the TUI.

## Accepted decisions

Plugins declare configuration; custom global and server screens are allowed. Unsupported players/mods/add-ons are hidden. Common console/files/backups remain reusable and may be adapted. Installed backend code is trusted, but user-facing operations still obey core authorization.

## Historical runtime alternatives — approved iframe choice below applies

### Shared forms and capabilities

Consume negotiated capabilities/type schema instead of global Java defaults. Render declared types, constraints and secret annotations; validate independently in the backend before mapping game files. An instance's plugin/type configuration and actual optional metrics drive create/import/detail/dashboard/public presentation. Preserve common resource cards and console/files/backups; add extra metrics from descriptors rather than per-game core branches. Do not fabricate zeros for missing observations.

Plugin management views call admin-only install/inventory/update/remove/policy APIs. Show source/version/platform compatibility, trusted-code warning, blocking association and deferred-update reasons. A hidden button is not authorization. Direct route/API access must be checked on the backend, including extension actions. Preserve existing CLI/public-link contracts; plugin management is administrative, not a public-link capability.

### Packaged custom screens and bridge (D-04 — accepted)

**Selected:** plugin-bundled static assets in one opaque sandboxed iframe runtime, with an authenticated, manifest-bound `MessageChannel` bridge. Host-loaded React modules are rejected: they couple plugin dependencies to the host bundler and expose the host page to plugin code. Do not add a second screen runtime without a separately accepted contract.

- The authenticated parent fetches only manifest-allowlisted assets through `GET /plugin-assets/{id}/{version}/{path...}`. Global navigation uses `/extensions/{pluginId}/{contributionId}`; server contributions render as tabs inside the existing server-detail page. Asset URLs and contribution identity include plugin ID and version. Relative HTML/CSS references are resolved against their packaged file, checked against the contribution's resource list, fetched by the parent and materialized as data URLs; nested CSS imports and `url()` assets follow the same check. HTTP(S), absolute, unlisted and cyclic resource references are never fetched. A screen is bounded to 128 unique resources and 32 MiB of resource bytes; excess fails closed with the contained screen error.
- HTML is rendered as opaque `srcdoc` with `sandbox="allow-scripts"` (never `allow-same-origin`), `referrerPolicy="no-referrer"`, and restrictive CSP: `default-src 'none'`; `data:` is enabled only for scripts, styles, images, fonts and media; no connections, forms, nested frames, objects or base URL. The iframe receives no cookie, bearer token, CLI token or direct network access.
- The parent transfers one `MessageChannel` port per mounted contribution and sends protocol-major-1 identity/context. Calls go through `POST /plugins/{id}/operations`; the core rechecks plugin version, contribution ID/resource, declared method, scope, type/provider/recipe identity, required capabilities and caller permission. The UI hiding a link is never authorization.
- Creation contributions use the same iframe/bridge mechanism but are administrator-only, bound to the selected manifest type and carry no existing server identity, filesystem path or consent. The core retains final validation, terms acceptance and provisioning jobs.
- Every executable plugin type requires a matching create contribution before it can create new servers. The schema remains backend validation, not a form fallback; legacy packages without a screen remain loadable/manageable but cannot create. Recipe creation retains its declarative schema flow and any existing explicitly bound optional provider contribution; no provider screen becomes mandatory for recipes.
- All packaged screens receive NaviServer theme CSS before plugin HTML/styles. Plugin CSS may override the low-specificity visual defaults; iframe sandbox, CSP and bridge boundaries are unchanged.
- Replacement/unmount closes the old port and keys downloaded HTML to the complete plugin/version/contribution/resource identity. Asset and provider failures produce a contained extension error while common server controls remain available; the bridge-ready acknowledgement is bounded to 10 seconds.

Alternatives and trust limits: host-loaded modules were rejected; an iframe is only a browser boundary, not a sandbox for trusted backend plugin processes. Direct route and bridge calls still require backend authorization. Fixture-backed browser results are recorded in [implementation evidence](../../../../docs/04-quality-operations/plugin-implementation-evidence.md); they do not establish the complete browser/version matrix or a real installed-package-to-daemon runtime.

Register global contributions by plugin and server tabs by plugin/type. On missing assets/plugin connection, contain the extension error so shared navigation/control stays usable. Clear contributions when an unused plugin is removed or its version is replaced; avoid stale tabs and cached configurations.

### Persistence and compatibility

Use the agreed configuration schema and generic association API from the kernel design. Route mutable configuration through a defined instance-level concurrency/version policy, not uncontrolled parallel file writes. Existing Java DTOs and UI behavior remain available through the Java migration compatibility policy. Do not force irrelevant Java RAM/runtime/loader fields into a Bedrock form.

## Risks / Trade-offs

- Dynamic screens enlarge the browser trust boundary → explicit D-04 review and direct-route/bridge negative tests.
- Author frontend dependencies conflict with host → packaged/runtime contract, not arbitrary host imports.
- Missing optional capabilities leave misleading panels → assert omission across dashboard, detail and public summaries.
- Secret settings leak through summaries/progress → secret annotations plus API/log filtering and tests.

## Rollout and rollback

First validate forms, capabilities and management views with a fixture plugin. Then add the single chosen custom-screen mechanism, one global page and one server tab. Keep existing Java screens functioning until its migration change establishes parity. Disable/unregister failed contributions without breaking core navigation. Changes in supported screen API versions require compatibility rejection or explicit migration, not blind reload.

## Historical preparation gates — resolved for the selected implementation

D-02 configuration validation/conflict behavior and D-04 screen runtime/bridge/security were accepted in the owner-approved implementation plan below and are implemented in the cited source/tests. The owner also selected the 30-second cancellation-acknowledgement timeout; remaining kernel/package acceptance limits and the unexecuted native-platform/browser matrices remain explicit and are not promoted as closed by this change. No new product permissions are assumed.

## Verification

[Canonical web scenarios](specs/plugin-web-ui/spec.md); TC-021, TC-025, TC-027 and shared TC-015–TC-019, TC-028. Render a real fixture global page/tab and non-Java form; omit players/add-ons; exercise unsupported fields, secret handling, unauthorized direct navigation/bridge calls, plugin disconnect and broken assets. Component tests alone do not prove browser isolation/rendered behavior.

## Approved implementation decisions — 2026-10-04

The owner accepted the detailed implementation plan: JSON-RPC 2.0 over Content-Length framed process pipes (10s handshake, 30s ordinary call; long jobs use IDs/cancellation), protocol/schema major 1, typed JSON configuration, independent Go SDK, ZIP release packages with checksum and staged rollback, public/private GitHub with core-only credentials, manual updates default and opt-in compatible stable minor/patch (24h configurable checking), iframe allow-scripts without allow-same-origin plus authorized MessageChannel bridge, and additive/idempotent Java migration retaining old DTOs and intentional default removal. These decisions resolve the corresponding earlier PROPOSED gates for implementation; historical alternatives above remain rationale, not competing active choices.

**Superseding backup rule:** ALL types require STOPPED and no live process. Reject active manual requests, defer scheduled requests, never stop/restart a game for backup. Includes/excludes are relative, exclusions win, symlinks are not followed, and an instance lifecycle lease prevents start during backup/restore. Hooks operate on stopped files only. Earlier live save/pause/restart examples are superseded.

Bedrock runtime validation uses an isolated Ubuntu x86_64 container; no Fedora-native claim. Declarative consent is required before actual provider downloads; the owner explicitly accepted the provider terms for the temporary BDS test. The first client attempt failed, but after correcting the allowlist entry the owner confirmed joining, playing and making a block change on the replacement empty world on 2026-10-26. After an explicitly authorized API stop/start returned the instance to `RUNNING` with world files retained, the owner confirmed reconnecting and that the world changes persisted. This is owner-reported recipe-path client/persistence acceptance only; no independent client log or changed-block screenshot was captured, and it does not establish acceptance of the distinct Bedrock plugin package. No remote publication or automatic archival is authorized.

## Observed implementation reconciliation

See [implementation evidence](../../../../docs/04-quality-operations/plugin-implementation-evidence.md) for commands and bounded acceptance. The approved decisions above supersede preparation-only statements, not unperformed verification. Ordinary host timeout/backoff fields are configurable programmatically; an administrator configuration-file surface is not established by those fields. These defaults are implementation choices, not performance or recovery objectives.

Long provisioning operations expose an operation ID with daemon-owned context, progress and owner/admin read/cancel access. Cancellation remains requested/running until the operation resolves; plugin loss is interrupted and mutable requests are not replayed automatically. Shared instance endpoint reservations distinguish TCP from UDP and reject overlapping protocol ranges across plugin identities for the whole game lifetime. Readiness uses a regular expression and cannot replace a pending stop with RUNNING.

Private GitHub credentials remain core-only. Packaged browser resources are manifest allowlisted; the iframe has scripts enabled but no same-origin grant, and authorized operations are server-scoped independently of trusted daemon-code permissions. Defaults and validation are applied before provisioning and returned configuration is validated before persistence; omitted secret fields are preserved under the configuration lease/revision guard.

Supported plugin data downgrade requires an existing version-specific SQLite/files snapshot; absence of the snapshot callback or target data is a rejection, never a binary-only downgrade. An update closes/reaps the old plugin before candidate handshake and revives the previous host after a failed activation when rollback succeeds. Games must already be stopped; maintenance does not stop them automatically.

## Approved creation-form follow-up

The Dashboard modal retains installed-type selection. Every executable plugin
type requires one matching `create` contribution to create new servers; a legacy
package without it may still load and manage existing associations but cannot
create for that type. The type schema remains the backend validation contract,
not a UI alternative. Recipe creation retains its declarative schema flow and
existing explicitly bound optional provider contribution; no provider UI
becomes mandatory for recipes. Missing type/screen lookup leaves plugin creation
unavailable; a failed declared screen must be retried rather than replaced with
schema fields. Option
queries use admin-only creation scope with core-bound type identity; the form
proposes drafts through MessageChannel. Authenticated HTML is rendered through
opaque `srcdoc` with restrictive CSP. NaviServer theme CSS precedes all packaged
screen styles and plugin CSS may override its visual defaults without changing
the iframe boundary. Consent and identified installation jobs remain
core-owned. Java uses its packaged creation screen with the native theme;
Bedrock packages `create.html` and obtains the current compatible stable BDS
version through admin-only `create.options` metadata, with no Java loader
choices or fabricated historical options.
