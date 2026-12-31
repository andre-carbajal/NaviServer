#!/usr/bin/env bash
# Prepare official adapters for NAVISERVER_DEV IDE/go-run executions.
# No game downloads, installations, publication or changes to server data.
#
# Resolution modes:
#   1. Remote fetch: NAVISERVER_FETCH_OFFICIAL_PLUGINS=1 delegates to
#      scripts/fetch-official-plugins.sh targeting dist/dev/plugins.
#   2. Explicit/sibling standalone repo: NAVISERVER_DEV_PLUGIN_DIRS (colon-separated)
#      or ../plugin-<id>.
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

for id in minecraft-java minecraft-bedrock terraria hytale; do
  if [[ "$id" == minecraft-bedrock && ( ( "$host_os" != linux && "$host_os" != windows ) || "$host_arch" != amd64 ) ]]; then
    printf 'Skipped Bedrock adapter: current build host is not linux/amd64 or windows/amd64.\n'
    continue
  fi
  if [[ "$id" == terraria && ( ( "$host_os" != linux && "$host_os" != windows && "$host_os" != darwin ) || "$host_arch" != amd64 ) ]]; then
    printf 'Skipped Terraria adapter: current build host is not linux/amd64, windows/amd64, or darwin/amd64.\n'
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
  else
    sibling_dir="$root/../plugin-$id"
    if [[ -d "$sibling_dir/cmd/$id" ]]; then
      source_dir="$sibling_dir"
      build_pkg="./cmd/$id"
      source_label="sibling ($sibling_dir)"
    elif [[ "$id" == terraria || "$id" == hytale ]]; then
      printf 'Skipped optional %s adapter: %s/cmd/%s not present.\n' "$id" "$sibling_dir" "$id"
      continue
    else
      printf 'No source found for %s: expected %s/cmd/%s.\n' "$id" "$sibling_dir" "$id" >&2
      printf 'Set NAVISERVER_DEV_PLUGIN_DIRS, clone ../plugin-%s, or run with NAVISERVER_FETCH_OFFICIAL_PLUGINS=1.\n' "$id" >&2
      exit 1
    fi
  fi

  (
    cd "$source_dir"
    go build -o "$out/$entry" "$build_pkg"
  )
  "$out/$entry" --write-ui "$out"
  "$out/$entry" --write-assets "$out"
  "$out/$entry" --manifest > "$out/manifest.json"
  printf 'Prepared %s adapter [%s]: %s\n' "$id" "$source_label" "$out"
done
