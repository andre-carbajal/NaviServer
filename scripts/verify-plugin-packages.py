#!/usr/bin/env python3
"""Verify the versioned plugin archives emitted by build-plugin-packages.sh."""

import hashlib
import json
import os
import platform
import subprocess
import sys
import tempfile
import zipfile
from pathlib import Path, PurePosixPath

TARGETS = {
    "minecraft-java": {
        ("linux", "amd64"),
        ("linux", "arm64"),
        ("windows", "amd64"),
        ("windows", "arm64"),
        ("darwin", "amd64"),
        ("darwin", "arm64"),
    },
    "minecraft-bedrock": {
        ("linux", "amd64"),
        ("windows", "amd64"),
    },
}


def current_host_target():
    system = platform.system().lower()
    machine = platform.machine().lower()
    arch_map = {
        "x86_64": "amd64",
        "amd64": "amd64",
        "aarch64": "arm64",
        "arm64": "arm64",
    }
    return system, arch_map.get(machine, machine)


def fail(message):
    raise SystemExit(message)


def verify(directory, version):
    expected = {
        f"{plugin}_{version}_{os_name}_{arch}.zip"
        for plugin, targets in TARGETS.items()
        for os_name, arch in targets
    }
    archives = {path.name: path for path in directory.glob("*.zip")}
    if set(archives) != expected:
        fail(
            f"archive set mismatch: missing={sorted(expected - set(archives))}, "
            f"extra={sorted(set(archives) - expected)}",
        )

    for name, archive in sorted(archives.items()):
        plugin, archive_version, os_name, arch = name[:-4].rsplit("_", 3)
        if archive_version != version or (os_name, arch) not in TARGETS.get(
                plugin,
                set(),
        ):
            fail(f"unexpected target or version in {name}")
        checksum_path = archive.with_name(name + ".sha256")
        digest = hashlib.sha256(archive.read_bytes()).hexdigest()
        fields = checksum_path.read_text(encoding="ascii").split()
        if not fields or fields[0].lower() != digest:
            fail(f"checksum mismatch: {name}")

        with zipfile.ZipFile(archive) as package:
            corrupt = package.testzip()
            if corrupt:
                fail(f"corrupt ZIP member {corrupt}: {name}")
            names = set(package.namelist())
            manifest = json.loads(package.read("manifest.json"))
            binary = plugin + (".exe" if os_name == "windows" else "")
            if manifest.get("id") != plugin or manifest.get("version") != version:
                fail(f"manifest identity/version mismatch: {name}")
            if manifest.get("entryPoint") != binary or binary not in names:
                fail(f"entrypoint mismatch: {name}")
            icon = manifest.get("icon")
            icon_path = PurePosixPath(icon or "")
            if (
                    not icon
                    or icon_path.is_absolute()
                    or ".." in icon_path.parts
                    or icon_path.suffix != ".png"
                    or icon not in names
                    or not package.read(icon).startswith(b"\x89PNG\r\n\x1a\n")
            ):
                fail(f"manifest PNG icon is missing or invalid: {name}")
            declared = {(item.get("os"), item.get("arch")) for item in
                manifest.get("platforms", [])}
            if declared != {(os_name, arch)}:
                fail(f"platform declaration mismatch: {name}")
            creation = next(
                (item for item in manifest.get("ui", []) if
                item.get("scope") == "create" and item.get("typeId") == plugin),
                None,
            )
            operations = {item.get("method"): item for item in
                manifest.get("operations", [])}
            if (
                    creation is None
                    or "create.options" not in creation.get("operations", [])
                    or operations.get("create.options", {}).get("scope") != "create"
                    or operations.get("create.options", {}).get("permission") != "admin"
                    or "create.html" not in names
                    or not package.read("create.html").strip()
            ):
                fail(f"creation UI contract is missing or invalid: {name}")
            if plugin == "minecraft-bedrock" and any(
                    PurePosixPath(path).name in {"bedrock_server", "bedrock_server.exe"}
                    for path in names
            ):
                fail(f"proprietary Bedrock server binary must not be bundled: {name}")

            if (os_name, arch) == current_host_target():
                if PurePosixPath(binary).name != binary:
                    fail(f"unsafe entrypoint path: {name}")
                with tempfile.TemporaryDirectory(prefix="navi-plugin-package-") as temp:
                    package.extract(binary, temp)
                    executable = Path(temp) / binary
                    os.chmod(executable, 0o700)
                    result = subprocess.run(
                        [str(executable), "--manifest"],
                        check=True,
                        capture_output=True,
                        text=True,
                        timeout=10,
                    )
                    actual = json.loads(result.stdout)
                    if actual.get("id") != plugin or actual.get("version") != version:
                        fail(f"packaged host binary identity/version mismatch: {name}")
        print(f"PASS {name}")


if __name__ == "__main__":
    if len(sys.argv) != 3:
        fail("usage: verify-plugin-packages.py <package-directory> <version>")
    verify(Path(sys.argv[1]), sys.argv[2])
