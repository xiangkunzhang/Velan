<div align="center">

# Velan · 微澜

**A Pure-Go Native Multi-Source Media Hub & Player**

Zero Electron · Zero WebView · Zero CGO

[![Go](https://img.shields.io/badge/Go-1.27.3+-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![License: MIT](https://img.shields.io/badge/License-MIT-2DD4BF.svg)](LICENSE)
[![CI](https://github.com/xiangkunzhang/Velan/actions/workflows/ci.yml/badge.svg)](https://github.com/xiangkunzhang/Velan/actions/workflows/ci.yml)
[![Release](https://github.com/xiangkunzhang/Velan/actions/workflows/release.yml/badge.svg)](https://github.com/xiangkunzhang/Velan/releases)

[English](README.md) · [简体中文](README.zh-CN.md)

</div>

---

**Velan** is a cross-platform desktop media hub and player written entirely in Go. It pairs a native acrylic UI (`mygo`) with hardware-accelerated `libmpv` playback (`purego`) and an in-process streaming gateway, unifying local libraries, private media servers, cloud drives, and live IPTV in a single lightweight binary.

## Features

- **Pure-Go Native UI & Acrylic Material**
  - Built on [`mygo`](https://github.com/egoist/mygo) with native macOS vibrancy / Windows Mica-Acrylic rendering, adjustable card opacity, and adaptive dark & light themes.
- **Hardware-Accelerated Playback (`libmpv` via `purego`)**
  - Zero-CGO dynamic loading of `libmpv` with native rendering surfaces on macOS, Windows, and Linux.
  - Supports multi-track audio/subtitle switching, speed & aspect-ratio controls, frame-accurate seeking, A-B loop, and mini/standalone player windows.
- **In-Process Streaming Gateway**
  - Embedded `127.0.0.1:0` HTTP Range 206 / HLS proxy with automatic header injection (`Referer`, `User-Agent`, `Cookie`, `Authorization`) and cross-source failover — no external proxy daemon needed.
- **Multi-Source Media Aggregation**
  - **Local Media**: Instant drag-and-drop playback for video/audio/images, folder playlists, bookmarks, and multi-library SQLite indexing (`modernc.org/sqlite` in WAL mode).
  - **Private & Cloud Libraries**: Unified support for **Emby**, **Jellyfin**, **fnOS**, **Alist**, and **WebDAV** with OS-native keyring credential storage.
  - **IPTV Live TV**: M3U/TXT subscriptions, XMLTV EPG program guides, real-time per-channel & per-line health probing, automatic fastest-line selection, and channel/group editing.
- **Native Danmaku Engine**
  - Parses XML/ASS danmaku with subtitle-safe bottom margin protection and crisp `2x` offscreen rendering.
- **Keyboard-First Productivity**
  - Global `Cmd+K` / `Ctrl+K` command bar for instant cross-source search and navigation, plus customizable playback shortcuts.

## Quick Start

### Prerequisites

- **Go**: `1.27.3` or later
- **libmpv**: Installed on your system (or bundled alongside the executable)
  - **macOS**: `brew install mpv`
  - **Ubuntu / Debian**: `sudo apt install libmpv-dev`
  - **Windows**: Place `libmpv-2.dll` / `mpv-2.dll` next to `Velan.exe` (or in `PATH`)

### Run from Source

```bash
git clone https://github.com/xiangkunzhang/Velan.git
cd Velan
go run .
```

### Build

```bash
# macOS (.app bundle)
./scripts/build-macos.sh

# Windows
go build -trimpath -ldflags="-s -w -H windowsgui" -o build/Velan.exe .

# Linux
./scripts/build-linux.sh
```

### Run Tests

```bash
go vet ./...
go test -race ./...
```

## Default Shortcuts

| Shortcut | Action |
|---|---|
| `Cmd+K` / `Ctrl+K` | Global search & command bar |
| `Cmd+O` / `Ctrl+O` | Open local media file |
| `Cmd+Shift+O` / `Ctrl+Shift+O` | Open local folder |
| `Cmd+U` / `Ctrl+U` | Open network stream URL |
| `Cmd+,` / `Ctrl+,` | Open settings |
| `Space` | Play / Pause |
| `Left` / `Right` | Seek backward / forward |
| `F` | Toggle fullscreen |

Playback shortcuts can be customized in **Settings → 播放快捷键 → 编辑快捷键**.

## Project Structure

```text
Velan/
├── main.go                  # Application entry point
├── internal/
│   ├── core/                # Domain models, MediaSource contracts, playback state, history & favorites
│   ├── gateway/             # In-process HTTP Range / HLS proxy gateway
│   ├── engine/              # libmpv purego bindings & native render surfaces
│   ├── danmaku/             # XML/ASS danmaku parser & renderer
│   ├── provider/            # Local SQLite index, IPTV (M3U/EPG/probe), Emby/Jellyfin/fnOS/Alist/WebDAV
│   ├── acrylic/             # Native vibrancy/acrylic material layer & wash tokens
│   ├── app/                 # UI theme, reusable pages, player stage, shell & guard tests
│   └── infra/               # Keyring, disk cache, image loader, store, diagnostics & logging
├── cmd/harness/             # UI verification harness submodule
├── scripts/                 # Platform packaging scripts (macOS / Windows / Linux)
└── docs/                    # Architecture, UI/UX design spec & roadmap
```

## Documentation

- [Architecture Blueprint](docs/VELAN_BLUEPRINT.md)
- [UI/UX Design Specification](docs/UI_UX_DESIGN.md)
- [Roadmap](docs/ROADMAP.md)

## Contributing

Issues and Pull Requests are welcome! Before submitting a PR, please ensure:

1. Domain packages (`internal/core`, `internal/gateway`, `internal/provider`) stay UI-agnostic (zero `mygo` imports).
2. UI changes pass the acrylic guard rules (`go test ./internal/app/guard`).
3. `go vet ./...` and `go test -race ./...` pass cleanly.

## License

MIT License — see [LICENSE](LICENSE) and [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
