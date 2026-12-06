# Velan-internal 代码资产与历史实现索引

> 本文档用于新开源仓库 `Velan` 开发期间快速检索 `Velan-internal`（`/Users/ekko/Documents/work/gitea/Duanju/github/Velan-internal`）中的成熟实现、架构经验与需剥离/重构模块。

---

## 1. 总体技术基线（已验证可复用）

- **Go 版本与核心依赖**（`go.mod`）：
  - Go `1.27.3`
  - UI 框架：`github.com/egoist/mygo v0.11.1`（零 WebView / 零 CGO 原生桌面 UI）
    - `v0.11.1` 已核实提供本项目要用的能力：`ui.ButtonBase` / `ui.CheckboxBase` /
      `ui.SegmentedBase` / `ui.TextInputBase` / `ui.DialogBase`、
      `ui.Element.FocusRing/FocusVisible/Role`、`ui.Painter.FocusRing`、
      `ui.Context.Vibrancy()`、`mygo.Window.SetVibrancy`、
      `mygo.VibrancyNone/Sidebar/Popover/Acrylic`（另有 `VibrancyMica`）。
    - `mygo.WindowOptions` 具备 `Transparent bool`、`BackgroundColor string`（CSS 语法）、
      `Vibrancy`、`TitleBarStyle`、`TitleBarHeight`。
  - FFI 调用：`github.com/ebitengine/purego v0.11.3`（零 CGO 动态加载 `libmpv` 及系统原生库）
  - 数据库：`modernc.org/sqlite v1.64.0`（纯 Go 编译 CGO SQLite）
  - WebSocket：`github.com/gorilla/websocket v1.5.3`
  - 材质系统：`internal/acrylic` 是 `mygo-acrylic` skill 资产的拷贝，偏离见
    `internal/acrylic/README-velan.md`
- **分层铁律**：
  - `internal/core`、`internal/provider`、`internal/gateway` 严禁 `import github.com/egoist/mygo`，保证领域逻辑可脱离窗口独立单测。
  - 所有 UI 状态严格归属主线程；网络/磁盘/解码放 goroutine，通过 `win.Update(...)` 回到主线程。
  - `ui.Element` 仅在当前构建帧有效，跨帧引用统一使用 `ui.Handle`。

---

## 2. 按模块分类的迁移策略与文件路径索引

### A. 可直接复用 / 轻度适配的核心底座（高价值资产）

| 模块 | `Velan-internal` 路径 | 核心能力与参考价值 | 新版迁移建议 |
| :--- | :--- | :--- | :--- |
| **领域模型与会话** | `internal/core/` | `model.go`（统一 `Kind` / `PlaySource`）、`provider.go`、`session.go`（`PlaybackSession` 断流重连与自愈状态机）、`queue.go`、`history.go`、`favorites.go`、`keymap.go`、`settings.go` | **直接复用核心模型**，按新 UI 扩展收藏分类（整剧/单集/频道/目录/歌单）与多源聚合结构 |
| **libmpv 引擎** | `internal/engine/mpv/` | `mpv.go`、`lib_darwin.go`、`lib_windows.go`、`lib_other.go`；`purego` 动态加载，统一 `hwdec=auto-safe`，`Snapshot.Epoch` 防连播跳集 | **桌面端直接复用**；移动端需新增 `engine` 抽象接口对接 `Media3` / `AVPlayer` |
| **视频渲染表面** | `internal/engine/surface/` | `surface_darwin.go`（`NSOpenGLView` 透明叠层）、`surface_windows.go`（`mpv_render_context("sw")` + `OverlayBitmap` 解决 `WS_EX_NOREDIRECTIONBITMAP` 遮挡） | **桌面端直接复用**，Windows/macOS 渲染坑已踩平 |
| **弹幕引擎** | `internal/danmaku/` | `local_parser.go`（XML/ASS 解析）、`normalize.go`、`scheduler.go`（严格跟随播放时钟）、`render.go`（2× 位图渲染） | **直接复用**，按新 UI 补齐底部 15% 防挡字幕区与关键词屏蔽 |
| **本地媒体库 (SQLite)** | `internal/provider/local/` | `db.go`（`modernc.org/sqlite` WAL + 读写分离双连接池）、`local.go`（两阶段增量扫描）、`metadata.go`（`.nfo` 与剧集识别） | **直接复用**，配合新 UI 多库隔离（电影剧集/动画/相册/音乐） |
| **Emby / Jellyfin** | `internal/provider/mediaserver/jfemby/` | `client.go`、`types.go`（完整 Emby/Jellyfin 浏览、搜索、播放接口） | **直接复用**；凭据改由系统原生密钥链存储 |
| **IPTV 模块** | `internal/provider/iptv/` | `m3u.go`、`epg.go`（`.xml`/`.xml.gz` 解析）、`manage.go`（订阅管理/多线路）、`provider.go` | **直接复用** |
| **基础设施层** | `internal/infra/` | `store/`（泛型原子 JSON 存储）、`cache/`（`MemLRU` + `DiskManager` 分区预算）、`imageloader/`（跨平台图片解码）、`logx/`（10MiB×5 轮转）、`diag/`（`SanitizeJSON` 脱敏诊断包）、`wakelock/`（macOS IOKit / Win `SetThreadExecutionState` 防休眠）、`mediakeys/`（macOS / Windows SMTC 系统媒体键）、`safego/` | **全部直接复用**，属于已打磨完成的生产级基础设施 |
| **构建与固化依赖** | `scripts/` & `assets/` | `build-macos.sh`、`build-windows.sh`、`assets/darwin/libmpv-universal.tar.gz`、`assets/windows/libmpv-2.dll.gz`、`Velan.icns` / `Velan.ico` | **复用打包脚本**；新增 macOS 公证（Notarization）CI 环节 |

---

### B. 需重构为进程内模式或 UI 重写的模块

| 模块 | `Velan-internal` 路径 | 现状说明 | 新版改造方向 |
| :--- | :--- | :--- | :--- |
| **流媒体网关** | `internal/gateway/server/` (`server.go`, `handlers.go`, `media.go`) & `internal/gateway/client/` (`supervisor.go`, `api.go`) | 旧版为独立子进程 `--gateway` + `Supervisor` + Token RPC；`media.go` 含 Range/HLS 代理能力 | **废除 `supervisor.go` 与子进程拉起**；将 `server/` 改造为进程内 `In-Process Gateway`（127.0.0.1 随机端口，函数/Channel 直调），完善 HTTP `Range 206` 以支持移动端 `Media3`/`AVPlayer` |
| **主壳与窗口管理** | `internal/app/shell/` (`app.go`, `player_window.go`, `local_lib.go`, `mediaserver.go`, `iptv_manage.go`) | 含单/多窗口播放窗切换、自动连播防焦点抢占（`startQueue` vs `startQueueAuto`） | **参考窗口与焦点逻辑**，按 `UI_UX_DESIGN.md` 重构左侧导航（`232px` / 折叠 `64px`）与底部 `⚙ 设置 + 6px 状态点` |
| **播放舞台与模板** | `internal/app/player/` (`stage.go`, `mini_stage.go`, `audio_stage.go`, `lrc.go`, `keymap_bind.go`, `profile_*.go`) | 已有 4 套 Profile、音频歌词 (`lrc.go`)、精简小窗 | **参考交互与状态机**，按新设计整合视频/直播、图片画廊、音频迷你条+沉浸展开三态 |
| **页面层** | `internal/app/pages/` (`home/`, `history/`, `detail/`, `list/`, `locallib/`, `mediaserver/`, `viewer/image_viewer.go`, `settings/`) | 已有各业务页面原型、图片查看器、设置页 | **按 `UI_UX_DESIGN.md` 全新重构**（统一顶部 `Cmd/Ctrl+K` 指挥栏、首页 Source Matrix 健康探测、聚合搜索、去进程运维化设置页） |
| **主题色板** | `internal/app/theme/` (`palette.go`, `theme.go`, `brand.go`) | 已有语义色板与品牌 SVG | **升级 Token** 为 `UI_UX_DESIGN.md` 第 1 节定义的深海微澜（`#0B0E14` + `#2DD4BF` / `#38BDF8`） |

---

### C. 合规剥离项（严禁带入新开源仓库 `Velan`）

| 模块 | `Velan-internal` 路径 | 剥离原因 |
| :--- | :--- | :--- |
| **内置商业短剧平台协议** | `internal/provider/online/` (`hongguo/`, `yeguo/`, `huangdou/`, `huangju/`, `dsd/`, `upstream/`, `legacymodel/`) 与 `data/config/app_device.json` | 含特定平台逆向签名、设备凭据与版权内容解析，**绝对不迁移**；新版仅在「扩展」模块提供公开规范与测试流示例 |
| **国内商业直播间** | `internal/provider/live/` (`bilibili.go`, `douyu.go`, `huya.go`, `ws_*.go`) | 若追求纯净合规定位，默认不内置商业直播平台爬虫；其中 WebSocket 弹幕解包思路可按需参考，不直接打包进核心 |
| **历史排查与内部计划** | `docs/PLAYBACK_TROUBLESHOOTING.md`、`docs/V0.3.x` / `V0.4.0` 笔记 | 属 `Velan-internal` 私有演进记录，不迁移至公开仓库 |

---

## 3. 关键历史踩坑记忆（避免重复踩坑）

1. **自动连播跳集 Bug**：`mpv.Snapshot` 必须携带单调递增 `Epoch`，且通过 `eofHandledEpoch` 去重，防止旧文件 EOF 事件重复触发跳两集（详见 `Velan-internal/docs/V0.4.0_NOTES.md`）。
2. **自动连播抢焦点**：区分手动切集（前置聚焦）与 EOF 自动连播（不抢焦点）。
3. **Windows DWM 合成遮挡**：`mygo` 在 Windows 启用 `WS_EX_NOREDIRECTIONBITMAP`，不能用普通 `WS_CHILD` 嵌入视频窗口，必须走 `mpv_render_context("sw")` + `OverlayBitmap`。
4. **跨平台单测时区**：CI 在 `ubuntu-latest`（UTC），时间格式化测试必须显式指定时区，禁止依赖 `time.Local`。
