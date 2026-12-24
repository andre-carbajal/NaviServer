#!/usr/bin/env bash
# Build local versioned packages only. Does not publish, install or download game artifacts.
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root"
version="${PLUGIN_VERSION:-1.0.0}"
identifier='(0|[1-9][0-9]*|[0-9A-Za-z-]*[A-Za-z-][0-9A-Za-z-]*)'
version_pattern="^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-${identifier}(\.${identifier})*)?(\+[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$"
if [[ ! "$version" =~ $version_pattern ]]; then
  printf 'PLUGIN_VERSION must be a semantic version: %s\n' "$version" >&2
  exit 2
fi
out="${PLUGIN_OUTPUT:-$root/dist/plugins}"
mkdir -p "$out"
stage="$(mktemp -d)"
trap 'rm -rf "$stage"' EXIT
# Override TARGETS with a space-separated list; never imply BDS game support from binary targets.
targets="${TARGETS:-linux/amd64 linux/arm64 windows/amd64 windows/arm64 darwin/amd64 darwin/arm64}"
for game in java bedrock; do
  id="minecraft-$game"
  go run "./cmd/plugins/$id" --manifest > "$stage/$id.json"
  go run "./cmd/plugins/$id" --write-ui "$stage/ui-$id"
  go run "./cmd/plugins/$id" --write-assets "$stage/assets-$id"
  for target in $targets; do
    os="${target%/*}"; arch="${target#*/}"
    if [[ "$game" == bedrock && "$target" != linux/amd64 && "$target" != windows/amd64 ]]; then continue; fi
    dir="$stage/$id-$os-$arch"; mkdir -p "$dir"
    binary="$id"; [[ "$os" == windows ]] && binary="$binary.exe"
    CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath -ldflags "-X naviserver/internal/gameplugins/$game.PluginVersion=$version" -o "$dir/$binary" "./cmd/plugins/$id"
    python3 - "$stage/$id.json" "$dir/manifest.json" "$version" "$binary" "$os" "$arch" <<'PYTHON'
import json, sys
src, dst, version, entry, osname, arch = sys.argv[1:]
m=json.load(open(src));m['version']=version;m['entryPoint']=entry
m['platforms']=[p for p in m['platforms'] if p['os']==osname and p['arch']==arch]
if not m['platforms']: raise SystemExit('No declared platform for target')
with open(dst,'w') as f: json.dump(m,f,indent=2);f.write('\n')
PYTHON
    cp "$stage/ui-$id/create.html" "$dir/create.html"
    cp -R "$stage/assets-$id/assets" "$dir/assets"
    archive="$out/${id}_${version}_${os}_${arch}.zip"
    python3 - "$dir" "$archive" <<'PYTHON'
import pathlib, sys, zipfile, hashlib
root=pathlib.Path(sys.argv[1]); archive=pathlib.Path(sys.argv[2])
with zipfile.ZipFile(archive,'w',zipfile.ZIP_DEFLATED) as z:
    for file in sorted(root.rglob('*')):
        if file.is_file(): z.write(file,file.relative_to(root).as_posix())
archive.with_name(archive.name+'.sha256').write_text(hashlib.sha256(archive.read_bytes()).hexdigest()+'\n')
PYTHON
    printf 'Built %s\n' "$archive"
  done
done
