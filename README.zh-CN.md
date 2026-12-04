# Velan（微澜）

[English](README.md)

**Velan（微澜）** 是一款零 Electron、零 WebView、纯 Go（无 CGO）打造的全端多源影音中心与播放器，支持本地即拖即播、本地多影视库、Emby / Jellyfin / 飞牛 fnOS / Alist / WebDAV 在线媒体库、IPTV 直播与原生弹幕。

## 核心特性

- **纯 Go 原生界面**：基于 [`mygo`](https://github.com/egoist/mygo) 构建，零 WebView、零 HTML/JS、零 CGO。
- **桌面硬解内核**：通过 [`purego`](https://github.com/ebitengine/purego) 动态加载 `libmpv`，支持 macOS / Windows / Linux 原生渲染表面。
- **进程内流媒体网关**：内置 `127.0.0.1:0` HTTP Range 206 / HLS 代理网关，单进程运行，彻底告别外部子进程运维。
- **多源影音聚合**：
  - 本地文件与文件夹即拖即播、快捷书签与轻量播单
  - 基于纯 Go `modernc.org/sqlite`（WAL 模式）的多独立本地影视库索引
  - 在线媒体库：Emby、Jellyfin、飞牛 fnOS、Alist、WebDAV（凭据强制写入系统原生密钥链）
  - IPTV 直播（M3U 订阅 + XMLTV 节目单）
  - 原生弹幕引擎（XML/ASS 解析、底部防挡字幕区、2× 离屏渲染）

## 架构与路线图

详见 [docs/VELAN_BLUEPRINT.md](docs/VELAN_BLUEPRINT.md) 与 [docs/ROADMAP.md](docs/ROADMAP.md)。

## 开源协议

MIT License — 详见 [LICENSE](LICENSE) 与 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
