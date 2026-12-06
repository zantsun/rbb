<div align="center">

# Rust Big Brother

Lightweight Windows desktop client for administering **Rust** game servers over WebRCON.

[![Release](https://img.shields.io/github/v/release/zantsun/rbb?include_prereleases)](https://github.com/zantsun/rbb/releases)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
![Platform](https://img.shields.io/badge/platform-Windows%2010%2F11-0078d6)

English · [Русский](README.ru.md)

<img src="docs/screenshot.png" alt="Rust Big Brother — Players tab" width="900">

</div>

## Features

- **Console** with command autocompletion, presets and full-text search over the log history
- **Chat** in real time, messages as the server, highlight filters by word / SteamID / name
- **Players**: online list and everyone ever seen, Steam VAC / game bans and country, team (teaminfo), colour markers and notes
- **Bans and mutes** with duration and reason, a command preview before sending, lifting from one place
- **Command templates** for vanilla Rust, oxide or your plugins
- **Several servers** with one-click switching; logs and players are kept per server
- **Tray, autostart, notifications**; English and Russian UI

## Download

Get `rbb.exe` from the [latest release](https://github.com/zantsun/rbb/releases) and run it — no installer.
Requires Windows 10/11 with WebView2 (preinstalled on current systems).

Data lives in `%AppData%\RustBigBrother\`. RCON passwords are stored in `config.json` in plain text, so keep that folder private; the Steam Web API key is kept in the Windows secure store (DPAPI).

## Build from source

Requirements: [Go 1.27+](https://go.dev/dl/), [Node.js 20+](https://nodejs.org/) and the Wails CLI.

```sh
go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1
git clone https://github.com/zantsun/rbb.git && cd rbb
wails build -platform windows/amd64 -o rbb.exe   # → build/bin/rbb.exe
```

Or with Docker only (works on Linux/macOS too):

```sh
DOCKER_BUILDKIT=1 docker build --target export --output type=local,dest=./dist-win -f Dockerfile.windows .
```

Development: `wails dev` for hot reload, `go test ./...` for tests, `go run ./cmd/rbb` for a headless console/chat stream.

## Support

If the project is useful to you, give it a ⭐ — it helps others find it.
<!-- Donation link will be added here. -->

## Contributing

Issues and pull requests are welcome. For bug reports, attach a crash report from *Settings → Application → Diagnostics*: it is sanitised and contains no addresses, passwords or IPs.

## Contributors

<a href="https://github.com/zantsun/rbb/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=zantsun/rbb" alt="Contributors">
</a>

## License

[MIT](LICENSE)
