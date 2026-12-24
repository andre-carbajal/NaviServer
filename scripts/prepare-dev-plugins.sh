#!/usr/bin/env bash
# Prepare the default adapter for NAVISERVER_DEV IDE/go-run executions.
# No game downloads, installations, publication or changes to server data.
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root"
for game in java bedrock; do
  id="minecraft-$game"
  if [[ "$game" == bedrock && ( ( "$(go env GOOS)" != linux && "$(go env GOOS)" != windows ) || "$(go env GOARCH)" != amd64 ) ]]; then
    printf 'Skipped Bedrock adapter: current build host is not linux/amd64 or windows/amd64.\n'
    continue
  fi
  entry="$id"
  if [[ "$(go env GOOS)" == windows ]]; then entry="$entry.exe"; fi
  out="$root/dist/dev/plugins/$id"
  mkdir -p "$out"
  go build -o "$out/$entry" "./cmd/plugins/$id"
  "$out/$entry" --write-ui "$out"
  "$out/$entry" --write-assets "$out"
  "$out/$entry" --manifest > "$out/manifest.json"
  printf 'Prepared default %s adapter: %s\n' "$game" "$out"
done
