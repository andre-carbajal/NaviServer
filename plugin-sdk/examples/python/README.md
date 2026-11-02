# Non-Go protocol fixture

`plugin.py` uses only Python standard-library APIs and implements protocol-major-1 framing, handshake, reconciliation, progress and cancellation. It is an interoperability example, not a downloadable game adapter.

Run `python3 plugin.py --manifest /absolute/path/to/manifest.json` for a raw stdin/stdout fixture. For package installation, provide an executable wrapper that resolves its adjacent manifest and launches this script; Python must exist on the declared platform. The daemon does not install arbitrary language runtimes automatically.

The fixture never launches games and rejects unknown methods. Package metadata must declare only operations actually implemented. Server contexts received during reconciliation describe existing games rather than instructions to restart them. Do not write logs to stdout.
