#!/usr/bin/env bash
# Prepare official adapters for NAVISERVER_DEV IDE/go-run executions.
# No game downloads, installations, publication or changes to server data.
#
# Resolution modes:
#   1. Remote fetch: NAVISERVER_FETCH_OFFICIAL_PLUGINS=1 delegates to
#      scripts/fetch-official-plugins.sh targeting dist/dev/plugins.
#   2. Explicit/sibling standalone repo: NAVISERVER_DEV_PLUGIN_DIRS (colon-separated)
#      or ../plugin-<id> when NAVISERVER_USE_SIBLING_PLUGINS=1 (or automatically if
#      cmd/plugins/<id> no longer exists in this repo).
#   3. In-repo fallback: builds ./cmd/plugins/<id> while present in NaviServer.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root"

host_os="$(go env GOOS)"
host_arch="$(go env GOARCH)"
out_root="$root/dist/dev/plugins"

if [[ "${NAVISERVER_FETCH_OFFICIAL_PLUGINS:-0}" == "1" ]]; then
  "$root/scripts/fetch-official-plugins.sh" --os "$host_os" --arch "$host_arch" --out "$out_root"
  if [[ -z "${NAVISERVER_DEV_PLUGIN_DIRS:-}" ]]; then
    exit 0
  fi
fi

find_explicit_plugin_dir() {
  local id="$1"
  local dirs_raw="${NAVISERVER_DEV_PLUGIN_DIRS:-}"
  if [[ -z "$dirs_raw" ]]; then
    return 1
  fi

  local IFS=':'
  local dir resolved
  for dir in $dirs_raw; do
    [[ -z "$dir" ]] && continue
    if [[ "$dir" == /* ]]; then
      resolved="$dir"
    else
      resolved="$root/$dir"
    fi
    if [[ -d "$resolved/cmd/$id" ]]; then
      printf '%s\n' "$resolved"
      return 0
    fi
  done
  return 1
}

for game in java bedrock; do
  id="minecraft-$game"
  if [[ "$game" == bedrock && ( ( "$host_os" != linux && "$host_os" != windows ) || "$host_arch" != amd64 ) ]]; then
    printf 'Skipped Bedrock adapter: current build host is not linux/amd64 or windows/amd64.\n'
    continue
  fi

  entry="$id"
  if [[ "$host_os" == windows ]]; then
    entry="$entry.exe"
  fi
  out="$out_root/$id"
  mkdir -p "$out"

  source_dir=""
  build_pkg=""
  source_label=""

  if explicit_dir="$(find_explicit_plugin_dir "$id")"; then
    source_dir="$explicit_dir"
    build_pkg="./cmd/$id"
    source_label="override ($explicit_dir)"
  elif [[ "${NAVISERVER_FETCH_OFFICIAL_PLUGINS:-0}" == "1" ]]; then
    continue
  elif [[ "${NAVISERVER_USE_SIBLING_PLUGINS:-0}" == "1" || ! -d "$root/cmd/plugins/$id" ]]; then
    sibling_dir="$root/../plugin-$id"
    if [[ -d "$sibling_dir/cmd/$id" ]]; then
      source_dir="$sibling_dir"
      build_pkg="./cmd/$id"
      source_label="sibling ($sibling_dir)"
    elif [[ "${NAVISERVER_USE_SIBLING_PLUGINS:-0}" == "1" ]]; then
      printf 'Sibling plugin repo not found for %s: expected %s/cmd/%s\n' "$id" "$sibling_dir" "$id" >&2
      exit 1
    else
      printf 'No source found for %s: cmd/plugins/%s is absent and %s/cmd/%s was not found.\n' "$id" "$id" "$sibling_dir" "$id" >&2
      printf 'Set NAVISERVER_DEV_PLUGIN_DIRS, clone ../plugin-%s, or run with NAVISERVER_FETCH_OFFICIAL_PLUGINS=1.\n' "$id" >&2
      exit 1
    fi
  else
    source_dir="$root"
    build_pkg="./cmd/plugins/$id"
    source_label="in-repo"
  fi

  (
    cd "$source_dir"
    go build -o "$out/$entry" "$build_pkg"
  )
  "$out/$entry" --write-ui "$out"
  "$out/$entry" --write-assets "$out"
  "$out/$entry" --manifest > "$out/manifest.json"
  printf 'Prepared %s adapter [%s]: %s\n' "$game" "$source_label" "$out"
done
