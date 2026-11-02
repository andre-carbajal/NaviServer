#!/usr/bin/env bash
# Prepare the default adapter for NAVISERVER_DEV IDE/go-run executions.
# No game downloads, installations, publication or changes to server data.
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root"
entry=minecraft-java
if [[ "$(go env GOOS)" == windows ]]; then entry="$entry.exe"; fi
out="$root/dist/dev/plugins/minecraft-java"
mkdir -p "$out"
go build -o "$out/$entry" ./cmd/plugins/minecraft-java
"$out/$entry" --write-ui "$out"
"$out/$entry" --manifest > "$out/manifest.json"
printf 'Prepared default Java adapter: %s\n' "$out"
