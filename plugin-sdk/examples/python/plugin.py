#!/usr/bin/env python3
"""Independent stdlib-only protocol fixture; never launches game processes.

Run with --manifest package/manifest.json. Handshake returns that manifest;
reconcile records context, extension.echo returns input, fixture.long emits
progress and accepts cancellation. stdout is reserved for framed JSON-RPC.
"""
import argparse
import json
import sys
import threading
import time

MAX_MESSAGE_BYTES = 16 * 1024 * 1024
write_lock = threading.Lock()
operation_lock = threading.Lock()
operations = {}
contexts = []


def send(message):
    body = json.dumps(message, separators=(",", ":")).encode("utf-8")
    if len(body) > MAX_MESSAGE_BYTES:
        raise ValueError("oversized message")
    with write_lock:
        sys.stdout.buffer.write(f"Content-Length: {len(body)}\r\n\r\n".encode() + body)
        sys.stdout.buffer.flush()


def read_message():
    length = None
    for _ in range(32):
        line = sys.stdin.buffer.readline(8193)
        if not line:
            return None
        if len(line) > 8192:
            raise ValueError("oversized header")
        if line == b"\r\n":
            break
        key, value = line.decode("ascii").strip().split(":", 1)
        if key.lower() == "content-length":
            if length is not None:
                raise ValueError("duplicate content length")
            length = int(value)
    if length is None or not 0 <= length <= MAX_MESSAGE_BYTES:
        raise ValueError("invalid content length")
    body = sys.stdin.buffer.read(length)
    if len(body) != length:
        raise ValueError("truncated message")
    request = json.loads(body)
    if request.get("jsonrpc") != "2.0":
        raise ValueError("unsupported protocol")
    return request


def dispatch(request, manifest, canceled):
    global contexts
    method, params = request["method"], request.get("params")
    result, error = None, None
    try:
        if method == "handshake":
            result = manifest
        elif method == "reconcile":
            contexts = params or []  # Recover context only; never launch a game.
        elif method == "extension.echo":
            result = params
        elif method == "fixture.long":
            for percent in range(0, 101, 10):
                if canceled.wait(0.05):
                    raise ValueError("operation canceled")
                send({
                    "jsonrpc": "2.0", "method": "progress", "params": {
                        "operationId": params["operationId"], "percent": percent,
                        "message": "fixture progress",
},
                })
        else:
            raise ValueError("unsupported method")
    except Exception as exc:
        error = {"code": -32000, "message": str(exc)}
    finally:
        operation_id = (
            (params or {}).get("operationId") if isinstance(params, dict) else None
        )
        with operation_lock:
            operations.pop(operation_id, None)
    if "id" in request:
        response = {
            "jsonrpc": "2.0",
            "id": request["id"],
            "error" if error else "result": error or result,
        }
        send(response)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--manifest", required=True)
    args = parser.parse_args()
    with open(args.manifest, encoding="utf-8") as file:
        manifest = json.load(file)
    try:
        while (request := read_message()) is not None:
            params = request.get("params") or {}
            operation_id = (
                params.get("operationId") if isinstance(params, dict) else None
            )
            with operation_lock:
                if request["method"] == "cancel":
                    if operation_id in operations:
                        operations[operation_id].set()
                    continue
                if operation_id and operation_id in operations:
                    send({
                        "jsonrpc": "2.0", "id": request.get("id"), "error": {
                            "code": -32602, "message": "duplicate operation ID",
},
                    })
                    continue
                canceled = threading.Event()
                if operation_id:
                    operations[operation_id] = canceled
            threading.Thread(
                target=dispatch,
                args=(request, manifest, canceled),
                daemon=True,
            ).start()
    except Exception as exc:
        print(f"protocol error: {exc}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
