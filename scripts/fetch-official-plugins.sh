#!/usr/bin/env bash
# Download, verify, and extract seeded official NaviServer plugins from GitHub Releases.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
catalog="$root/internal/plugins/official_plugins.json"
target_os="${GOOS:-}"
target_arch="${GOARCH:-}"
out_dir="${OUT_DIR:-$root/dist/plugins}"
dry_run=0

resolve_host_os() {
  if command -v go >/dev/null 2>&1; then
    go env GOOS
    return
  fi
  case "$(uname -s)" in
    Linux) printf 'linux\n' ;;
    Darwin) printf 'darwin\n' ;;
    MINGW*|MSYS*|CYGWIN*) printf 'windows\n' ;;
    *) uname -s | tr '[:upper:]' '[:lower:]' ;;
  esac
}

resolve_host_arch() {
  if command -v go >/dev/null 2>&1; then
    go env GOARCH
    return
  fi
  case "$(uname -m)" in
    x86_64|amd64) printf 'amd64\n' ;;
    aarch64|arm64) printf 'arm64\n' ;;
    *) uname -m ;;
  esac
}

usage() {
  cat <<'EOF'
Usage: fetch-official-plugins.sh [options]

Options:
  --os, --goos <os>        Target GOOS (default: GOOS env or `go env GOOS`)
  --arch, --goarch <arch>  Target GOARCH (default: GOARCH env or `go env GOARCH`)
  -o, --out <dir>          Output directory (default: dist/plugins)
  --catalog <file>         Catalog JSON path (default: internal/plugins/official_plugins.json)
  --dry-run                Print resolved download URLs and targets without downloading
  -h, --help               Show this help message

Environment:
  GOOS, GOARCH             Fallback target platform when flags are omitted
  OUT_DIR                  Fallback output directory when --out is omitted
  GITHUB_TOKEN             Optional GitHub token for authenticated release downloads
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --os|--goos)
      if [[ $# -lt 2 ]]; then
        printf 'Missing value for %s\n' "$1" >&2
        exit 2
      fi
      target_os="$2"
      shift 2
      ;;
    --arch|--goarch)
      if [[ $# -lt 2 ]]; then
        printf 'Missing value for %s\n' "$1" >&2
        exit 2
      fi
      target_arch="$2"
      shift 2
      ;;
    -o|--out)
      if [[ $# -lt 2 ]]; then
        printf 'Missing value for %s\n' "$1" >&2
        exit 2
      fi
      out_dir="$2"
      shift 2
      ;;
    --catalog)
      if [[ $# -lt 2 ]]; then
        printf 'Missing value for %s\n' "$1" >&2
        exit 2
      fi
      catalog="$2"
      shift 2
      ;;
    --dry-run)
      dry_run=1
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      printf 'Unknown argument: %s\n' "$1" >&2
      usage >&2
      exit 2
      ;;
  esac
done

if [[ -z "$target_os" ]]; then
  target_os="$(resolve_host_os)"
fi
if [[ -z "$target_arch" ]]; then
  target_arch="$(resolve_host_arch)"
fi

if [[ ! -f "$catalog" ]]; then
  printf 'Official plugin catalog not found: %s\n' "$catalog" >&2
  exit 1
fi

plan="$(python3 - "$catalog" "$target_os" "$target_arch" <<'PYTHON'
import json
import sys
from pathlib import Path

catalog_path = Path(sys.argv[1])
target_os = sys.argv[2]
target_arch = sys.argv[3]

entries = json.loads(catalog_path.read_text(encoding="utf-8"))
if not isinstance(entries, list):
    raise SystemExit("official_plugins.json must contain a JSON array")

for entry in entries:
    if not entry.get("seed"):
        continue
    plugin_id = str(entry.get("id", "")).strip()
    version = str(entry.get("seedVersion", "")).strip()
    repo = str(entry.get("repository", "")).strip().rstrip("/")
    if not plugin_id or not version or not repo:
        raise SystemExit(f"incomplete seeded plugin entry: {entry!r}")

    platforms = entry.get("platforms") or []
    supported = any(
        isinstance(p, dict) and p.get("os") == target_os and p.get("arch") == target_arch
        for p in platforms
    )
    if not supported:
        print(f"SKIP\t{plugin_id}\t{version}\t-\t-\t-")
        continue

    archive = f"{plugin_id}_{version}_{target_os}_{target_arch}.zip"
    base_url = f"{repo}/releases/download/v{version}"
    zip_url = f"{base_url}/{archive}"
    sha_url = f"{base_url}/{archive}.sha256"
    print(f"MATCH\t{plugin_id}\t{version}\t{zip_url}\t{sha_url}\t{archive}")
PYTHON
)"

if [[ -z "$plan" ]]; then
  printf 'No seeded official plugins found in %s\n' "$catalog"
  exit 0
fi

stage=""
if [[ "$dry_run" -eq 0 ]]; then
  stage="$(mktemp -d)"
  trap 'rm -rf "$stage"' EXIT
  mkdir -p "$out_dir"
fi

curl_args=(-fsSL)
if [[ -n "${GITHUB_TOKEN:-}" ]]; then
  curl_args+=(-H "Authorization: Bearer ${GITHUB_TOKEN}")
fi

fetched_count=0
while IFS=$'\t' read -r status id version zip_url sha_url archive_name; do
  if [[ "$status" == "SKIP" ]]; then
    printf 'Skipped %s (v%s): unsupported target %s/%s.\n' "$id" "$version" "$target_os" "$target_arch"
    continue
  fi

  dest="$out_dir/$id"
  if [[ "$dry_run" -eq 1 ]]; then
    printf '[dry-run] %s v%s (%s/%s)\n' "$id" "$version" "$target_os" "$target_arch"
    printf '  zip:    %s\n' "$zip_url"
    printf '  sha256: %s\n' "$sha_url"
    printf '  target: %s\n' "$dest"
    fetched_count=$((fetched_count + 1))
    continue
  fi

  zip_file="$stage/$archive_name"
  sha_file="$stage/$archive_name.sha256"
  extract_dir="$stage/extract-$id"

  printf 'Downloading %s v%s (%s/%s)...\n' "$id" "$version" "$target_os" "$target_arch"
  curl "${curl_args[@]}" -o "$zip_file" "$zip_url"
  curl "${curl_args[@]}" -o "$sha_file" "$sha_url"

  python3 - "$zip_file" "$sha_file" "$extract_dir" "$target_os" <<'PYTHON'
import hashlib
import json
import os
import stat
import sys
import zipfile
from pathlib import Path, PurePosixPath

zip_path = Path(sys.argv[1])
sha_path = Path(sys.argv[2])
extract_dir = Path(sys.argv[3])
target_os = sys.argv[4]

fields = sha_path.read_text(encoding="ascii").split()
if not fields:
    raise SystemExit(f"empty checksum file: {sha_path.name}")
expected = fields[0].lower()
if len(expected) != 64 or any(c not in "0123456789abcdef" for c in expected):
    raise SystemExit(f"invalid SHA256 checksum format in {sha_path.name}: {expected!r}")

actual = hashlib.sha256(zip_path.read_bytes()).hexdigest().lower()
if actual != expected:
    raise SystemExit(
        f"SHA256 mismatch for {zip_path.name}: expected {expected}, got {actual}"
    )

extract_dir.mkdir(parents=True, exist_ok=True)
resolved_root = extract_dir.resolve()

with zipfile.ZipFile(zip_path) as zf:
    corrupt = zf.testzip()
    if corrupt is not None:
        raise SystemExit(f"corrupt ZIP member {corrupt} in {zip_path.name}")

    for info in zf.infolist():
        member = PurePosixPath(info.filename)
        if member.is_absolute() or ".." in member.parts:
            raise SystemExit(f"unsafe ZIP member path: {info.filename}")
        dest_path = (extract_dir / Path(*member.parts)).resolve()
        if dest_path != resolved_root and resolved_root not in dest_path.parents:
            raise SystemExit(f"ZIP member escapes target directory: {info.filename}")

        if info.is_dir():
            dest_path.mkdir(parents=True, exist_ok=True)
            continue

        dest_path.parent.mkdir(parents=True, exist_ok=True)
        with zf.open(info, "r") as src, open(dest_path, "wb") as dst:
            dst.write(src.read())

        unix_mode = (info.external_attr >> 16) & 0o777
        if unix_mode:
            os.chmod(dest_path, unix_mode)

manifest_path = extract_dir / "manifest.json"
if not manifest_path.is_file():
    raise SystemExit(f"extracted archive {zip_path.name} is missing manifest.json")

manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
entry_point = manifest.get("entryPoint")
if entry_point and target_os != "windows":
    entry_path = (extract_dir / entry_point).resolve()
    if entry_path.is_file() and resolved_root in entry_path.parents:
        current_mode = entry_path.stat().st_mode
        os.chmod(entry_path, current_mode | stat.S_IXUSR | stat.S_IXGRP | stat.S_IXOTH)
PYTHON

  rm -rf "$dest"
  mv "$extract_dir" "$dest"
  printf 'Fetched %s v%s (%s/%s) -> %s\n' "$id" "$version" "$target_os" "$target_arch" "$dest"
  fetched_count=$((fetched_count + 1))
done <<< "$plan"

if [[ "$fetched_count" -eq 0 ]]; then
  printf 'No seeded official plugins matched target %s/%s.\n' "$target_os" "$target_arch" >&2
  exit 1
fi
