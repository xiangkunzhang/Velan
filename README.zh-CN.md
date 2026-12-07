<div align="center">

# Velan · 微澜

**纯 Go 原生多源影音中心与播放器**

零 Electron · 零 WebView · 零 CGO

[![Go](https://img.shields.io/badge/Go-1.27.3+-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![License: MIT](https://img.shields.io/badge/License-MIT-2DD4BF.svg)](LICENSE)
[![CI](https://github.com/xiangkunzhang/Velan/actions/workflows/ci.yml/badge.svg)](https://github.com/xiangkunzhang/Velan/actions/workflows/ci.yml)
[![Release](https://github.com/xiangkunzhang/Velan/actions/workflows/release.yml/badge.svg)](https://github.com/xiangkunzhang/Velan/releases)

[English](README.md) · [简体中文](README.zh-CN.md)

</div>

---

**Velan（微澜）** 是一款完全使用 Go 编写的跨平台桌面影音中心与播放器。基于 `mygo` 原生界面与系统级亚克力磨砂材质，结合 `purego` 动态加载 `libmpv` 硬解内核与进程内流媒体网关，将本地媒体库、私有片库、网盘与 IPTV 直播聚合于单一轻量二进制中。

## 核心特性

- **纯 Go 原生界面与亚克力材质**
  - 基于 [`mygo`](https://github.com/egoist/mygo) 构建，支持 macOS Vibrancy / Windows Mica·Acrylic 系统磨砂、工作卡不透明度调节以及暗色/亮色双主题。
- **桌面硬解播放内核（`libmpv` + `purego`）**
  - 零 CGO 动态加载 `libmpv`，支持 macOS / Windows / Linux 原生渲染表面。
  - 支持音轨/字幕切换、倍速与画面比例调节、逐帧微调、A-B 循环、独立窗口与迷你悬浮窗。
- **进程内流媒体网关**
  - 内置 `127.0.0.1:0` HTTP Range 206 / HLS 代理网关，自动注入请求头（`Referer`、`User-Agent`、`Cookie`、`Authorization`）并支持跨源自动容灾切换，无需维护外部子进程。
- **多源影音聚合**
  - **本地媒体**：支持视频/音频/图片即拖即播、目录连续播放、书签收藏，以及基于纯 Go `modernc.org/sqlite`（WAL 模式）的多独立本地媒体库索引。
  - **在线媒体库**：统一接入 **Emby**、**Jellyfin**、**飞牛 fnOS**、**Alist** 与 **WebDAV**，凭据写入系统原生密钥链。
  - **IPTV 电视直播**：支持 M3U/TXT 订阅、XMLTV 节目单（EPG）、逐台实时增量测活、逐线路延迟探测与自动优选、频道与分组编辑管理。
- **原生弹幕引擎**
  - 支持 XML/ASS 弹幕解析、底部防遮挡字幕保护区与 `2×` 离屏高清渲染。
- **键盘优先效率**
  - 支持 `⌘K` / `Ctrl+K` 全局搜索与命令面板一键直达任意资源，支持弹窗自定义播放快捷键与冲突检测。

## 快速开始

### 环境准备

- **Go**：`1.27.3` 及以上版本
- **libmpv**：系统已安装（或随可执行文件同目录放置）
  - **macOS**：`brew install mpv`
  - **Ubuntu / Debian**：`sudo apt install libmpv-dev`
  - **Windows**：将 `libmpv-2.dll` / `mpv-2.dll` 置于 `Velan.exe` 同级目录或加入 `PATH`

### 源码运行

```bash
git clone https://github.com/xiangkunzhang/Velan.git
cd Velan
go run .
```

### 打包构建

```bash
# macOS (.app 应用包)
./scripts/build-macos.sh

# Windows
go build -trimpath -ldflags="-s -w -H windowsgui" -o build/Velan.exe .

# Linux
./scripts/build-linux.sh
```

### 运行测试

```bash
go vet ./...
go test -race ./...
```

## 默认快捷键

| 快捷键 | 功能 |
|---|---|
| `⌘K` / `Ctrl+K` | 呼出全局搜索与命令面板 |
| `⌘O` / `Ctrl+O` | 打开本地视频或音频文件 |
| `⌘⇧O` / `Ctrl+Shift+O` | 打开本地文件夹连续播放 |
| `⌘U` / `Ctrl+U` | 打开网络流 URL / M3U8 |
| `⌘,` / `Ctrl+,` | 打开应用设置与外观调节 |
| `Space` | 播放 / 暂停 |
| `←` / `→` | 快退 / 快进 |
| `F` | 切换全屏 |

播放相关快捷键可在 **设置 → 快捷操作与键盘导航 → 编辑快捷键** 弹窗中自定义。

## 项目结构

```text
Velan/
├── main.go                  # 应用入口
├── internal/
│   ├── core/                # 领域模型、MediaSource 抽象、播放状态机、历史与收藏
│   ├── gateway/             # 进程内 HTTP Range / HLS 代理网关
│   ├── engine/              # libmpv purego 绑定与原生渲染表面
│   ├── danmaku/             # XML/ASS 弹幕解析与渲染引擎
│   ├── provider/            # 本地 SQLite 索引、IPTV（M3U/EPG/测活）、Emby/Jellyfin/fnOS/Alist/WebDAV
│   ├── acrylic/             # 原生亚克力磨砂材质层与 Wash 控件梯
│   ├── app/                 # 主题、页面组件、播放器舞台、应用壳层与架构守卫测试
│   └── infra/               # 系统密钥链、磁盘缓存、图片加载器、持久化存储与诊断日志
├── cmd/harness/             # UI 验证与截图测试子模块
├── scripts/                 # 跨平台打包脚本（macOS / Windows / Linux）
└── docs/                    # 架构蓝图、UI/UX 设计规范与路线图
```

## 相关文档

- [架构设计蓝图](docs/VELAN_BLUEPRINT.md)
- [UI/UX 设计规范](docs/UI_UX_DESIGN.md)
- [版本路线图](docs/ROADMAP.md)

## 参与贡献

欢迎提交 Issue 与 Pull Request！提交前请确认：

1. 领域与数据层（`internal/core`、`internal/gateway`、`internal/provider`）保持纯粹，不引入 `mygo` 依赖。
2. 界面改动通过亚克力材质守卫测试（`go test ./internal/app/guard`）。
3. `go vet ./...` 与 `go test -race ./...` 全部通过。

## 开源协议

MIT License — 详见 [LICENSE](LICENSE) 与 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
