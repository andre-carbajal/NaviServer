#!/usr/bin/env bash
set -euo pipefail

if [[ $# -ne 1 || ! -f "$1" ]]; then
    echo "usage: $0 <naviserver.deb>" >&2
    exit 2
fi
command -v dpkg-deb >/dev/null || { echo "dpkg-deb is required" >&2; exit 2; }

package="$1"
arch="$(dpkg-deb -f "$package" Architecture)"
root="$(mktemp -d)"
trap 'rm -rf "$root"' EXIT
dpkg-deb -x "$package" "$root"

plugins=(minecraft-java)
if [[ "$arch" == "amd64" ]]; then
    plugins+=(minecraft-bedrock)
fi

required_paths=(
    opt/naviserver/naviserver-server
    opt/naviserver/web_dist/index.html
    usr/share/applications/naviserver.desktop
    usr/local/bin/naviserver-cli
    usr/share/pixmaps/naviserver.png
)
exec_paths=(
    opt/naviserver/naviserver-server
    usr/local/bin/naviserver-cli
)
for plugin in "${plugins[@]}"; do
    required_paths+=(
        "opt/naviserver/plugins/$plugin/$plugin"
        "opt/naviserver/plugins/$plugin/manifest.json"
        "opt/naviserver/plugins/$plugin/create.html"
        "opt/naviserver/plugins/$plugin/assets/$plugin.png"
    )
    exec_paths+=("opt/naviserver/plugins/$plugin/$plugin")
done

for path in "${required_paths[@]}"; do
    [[ -f "$root/$path" ]] || { echo "missing package file: /$path" >&2; exit 1; }
done

for plugin in "${plugins[@]}"; do
    manifest="$root/opt/naviserver/plugins/$plugin/manifest.json"
    for pattern in "\"id\"[[:space:]]*:[[:space:]]*\"$plugin\"" "\"icon\"[[:space:]]*:[[:space:]]*\"assets/$plugin\\.png\"" "\"path\"[[:space:]]*:[[:space:]]*\"create\\.html\"" "\"typeId\"[[:space:]]*:[[:space:]]*\"$plugin\""; do
        grep -Eq "$pattern" "$manifest" || { echo "invalid $plugin manifest: missing $pattern" >&2; exit 1; }
    done
    [[ -s "$root/opt/naviserver/plugins/$plugin/create.html" ]] || { echo "empty $plugin creation UI" >&2; exit 1; }
done

for path in "${exec_paths[@]}"; do
    [[ -x "$root/$path" ]] || { echo "not executable in package: /$path" >&2; exit 1; }
done

depends="$(dpkg-deb -f "$package" Depends)"
IFS=',' read -r -a declared <<< "$depends"
for required in libc6 libgtk-3-0 libayatana-appindicator3-1 ca-certificates; do
    found=false
    for field in "${declared[@]}"; do
        name="${field%%(*}"
        name="${name//[[:space:]]/}"
        [[ "$name" == "$required" ]] && found=true
    done
    [[ "$found" == true ]] || { echo "missing package dependency: $required (Depends: $depends)" >&2; exit 1; }
done

echo "PASS $package: app, web UI, Java/Bedrock plugins, icons, and runtime dependencies"
