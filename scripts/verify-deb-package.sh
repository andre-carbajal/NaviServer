#!/usr/bin/env bash
set -euo pipefail

if [[ $# -ne 1 || ! -f "$1" ]]; then
    echo "usage: $0 <naviserver.deb>" >&2
    exit 2
fi
command -v dpkg-deb >/dev/null || { echo "dpkg-deb is required" >&2; exit 2; }

package="$1"
root="$(mktemp -d)"
trap 'rm -rf "$root"' EXIT
dpkg-deb -x "$package" "$root"

for path in \
    opt/naviserver/naviserver-server \
    opt/naviserver/web_dist/index.html \
    opt/naviserver/plugins/minecraft-java/minecraft-java \
    opt/naviserver/plugins/minecraft-java/manifest.json \
    opt/naviserver/plugins/minecraft-java/create.html \
    opt/naviserver/plugins/minecraft-java/assets/minecraft-java.png \
    opt/naviserver/plugins/minecraft-bedrock/minecraft-bedrock \
    opt/naviserver/plugins/minecraft-bedrock/manifest.json \
    opt/naviserver/plugins/minecraft-bedrock/create.html \
    opt/naviserver/plugins/minecraft-bedrock/assets/minecraft-bedrock.png \
    usr/share/applications/naviserver.desktop \
    usr/local/bin/naviserver-cli \
    usr/share/pixmaps/naviserver.png; do
    [[ -f "$root/$path" ]] || { echo "missing package file: /$path" >&2; exit 1; }
done

for plugin in minecraft-java minecraft-bedrock; do
    manifest="$root/opt/naviserver/plugins/$plugin/manifest.json"
    for expected in "\"id\":\"$plugin\"" "\"icon\":\"assets/$plugin.png\"" "\"path\":\"create.html\"" "\"typeId\":\"$plugin\""; do
        grep -Fq "$expected" "$manifest" || { echo "invalid $plugin manifest: missing $expected" >&2; exit 1; }
    done
    [[ -s "$root/opt/naviserver/plugins/$plugin/create.html" ]] || { echo "empty $plugin creation UI" >&2; exit 1; }
done

for path in \
    opt/naviserver/naviserver-server \
    usr/local/bin/naviserver-cli \
    opt/naviserver/plugins/minecraft-java/minecraft-java \
    opt/naviserver/plugins/minecraft-bedrock/minecraft-bedrock; do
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
