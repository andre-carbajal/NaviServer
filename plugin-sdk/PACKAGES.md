# Versioned plugin packages

Publish a stable semantic-version GitHub Release with exactly one archive for each supported host named `<plugin>_<version>_<goos>_<goarch>.zip`, and exactly one `<archive>.sha256` companion containing its SHA256 hex digest. The daemon selects the exact release-version/host suffix, then checks that the package ID/version match the filename and manifest. Install accepts a canonical `https://github.com/owner/repository` URL and optional release tag. No source compilation or installation scripts execute.

The archive root contains `manifest.json`, its declared executable entrypoint, and optional bundled UI resources. The manifest uses the SDK schema/protocol and declares daemon version compatibility, platforms, server types, configuration and capabilities. Paths are relative, normalized and cannot contain backslashes, colons, traversal or symlinks. Limits are 256 MiB downloaded, 512 MiB expanded, 10,000 entries and a 2 MiB release response. Entry files are extracted with executable permission for portable native binaries.

SHA256 detects corruption; an author-controlled checksum is **not author authentication**. Installed native plugins have daemon permissions. Administrators must trust the repository and author before installation. Optional GitHub credentials are persisted privately (0600) and sent only to the configured GitHub API origin; redirects strip Authorization. Credentials never appear in inventory or response errors.

Packages are staged and validated before execution. Activation writes a durable transaction journal before snapshotting data or replacing the host. The candidate must handshake, any plugin-data snapshot must commit, and inventory persistence must succeed before the journal's completion marker makes the new version authoritative. Failure and restart recovery restore the previous inventory/data and remove only the unreferenced candidate; a completed transaction keeps the new version and finalizes its snapshot. Recovery runs before plugin hosts are exposed and fails closed if inventory, snapshot or prior-host recovery cannot be reconciled. Old successful package versions remain on disk; configuration/schema downgrade is not automatic and requires a compatible version-specific data snapshot. A new package cannot mutate application configuration as part of activation. The daemon release compatibility range is enforced on release builds; local `dev` builds validate the manifest but have no stable daemon version to compare.

All start/import/configuration/backup operations must use the same `Manager.Acquire(pluginID)` lease as update/removal. Update additionally checks real game state through `CanUpdate`; removal checks all associated records through `CanRemove`. No games are stopped automatically. Backend integration must install these callbacks; without them the manager cannot inspect game associations itself.

Update policy is manual by default. Automatic mode is explicitly enabled, checks stable releases at a configurable interval (24 hours initially), accepts only newer releases in the installed major, and defers activation while game/operations guards fail. The scheduler scans every minute, with provider calls controlled by the per-plugin interval. A stopped transition may initiate an explicit Update retry; otherwise the next scheduled check retries. Source-less bundled packages require published source configuration before remote update.

Production inventory is stored transactionally in the existing SQLite database; legacy private JSON inventory is migrated once. Standalone fixture managers retain atomic JSON persistence. Credentials use private fsynced temporary files plus atomic rename. Removed bundled plugins have durable tombstones so an ordinary daemon restart does not reinstall them. Neither package rollback nor plugin reconnection promises game survival across daemon shutdown.

## Screen bridge

Declare each `ui` contribution's `id`, `title`, `scope` (`global` or `server`), relative HTML `path`, optional `typeId` and `operations` method allowlist. Declare each method in manifest `operations` with its scope and existing permission requirement. The backend checks the authenticated caller and contribution; hiding a button is not authorization.

HTML assets are framed in an opaque-origin `sandbox="allow-scripts"` iframe. Do not expect access to the host document, cookies, frontend dependency injection, or direct authenticated fetch. Register a `message` listener; accept initialization only from `event.source === parent` and `event.data.type === 'naviserver:init'`. Take `event.ports[0]`, send `{type:'naviserver:ready'}` through that port, then submit `{id:'unique-request-id',method:'declared.method',params:{}}`. The host responds `{id,result}` or `{id,error}`. Initialization supplies protocol major, plugin/contribution identity and optional server ID, never credentials. The host enforces the bound context regardless of screen parameters. Screens must acknowledge readiness within ten seconds; missing assets/unresponsive bridge are contained in the extension view.

Example:

```js
window.addEventListener('message', event => {
  if (event.source !== parent || event.data?.type !== 'naviserver:init') return;
  const bridge = event.ports[0];
  if (!bridge) return;
  bridge.postMessage({type:'naviserver:ready'});
  bridge.onmessage = result => { /* render correlated results */ };
  // bridge.postMessage({id:'request-1',method:'example.read',params:{}});
});
```
