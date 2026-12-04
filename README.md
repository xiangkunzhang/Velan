# Velan

[中文说明](README.zh-CN.md)

**Velan** is a pure-Go (zero Electron, zero WebView, zero CGO) multi-source media hub and player designed for desktop, mobile, and living-room platforms.

## Highlights

- **Pure Go Native UI**: Built with [`mygo`](https://github.com/egoist/mygo) — zero WebView, zero HTML/JS, zero CGO.
- **Desktop Hardware Playback**: Dynamically loads `libmpv` via [`purego`](https://github.com/ebitengine/purego) with native rendering surfaces on macOS, Windows, and Linux.
- **In-Process Streaming Gateway**: Embedded `127.0.0.1:0` HTTP Range 206 / HLS proxy running in-process without external daemon/subprocess management.
- **Multi-Source Media Hub**:
  - Instant local file & folder drag-and-drop playback
  - Local multi-library indexing powered by pure-Go `modernc.org/sqlite` (WAL mode)
  - Online media servers: Emby, Jellyfin, fnOS, Alist, WebDAV (credentials stored in native OS keyring)
  - IPTV (M3U playlists + XMLTV EPG)
  - Native Danmaku engine (XML/ASS parsing, subtitle-safe bottom margin, 2× offscreen rendering)

## Architecture & Roadmap

See [docs/VELAN_BLUEPRINT.md](docs/VELAN_BLUEPRINT.md) and [docs/ROADMAP.md](docs/ROADMAP.md).

## License

MIT License — see [LICENSE](LICENSE) and [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
