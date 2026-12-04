# Velan（微澜）全端开源重构工程与 UX/UI 完整蓝图

> **文档用途**：作为公开开源仓库 `github.com/xiangkunzhang/Velan` 从零重构的唯一工程基准与设计规范（适配 Antigravity / AI Agent 分阶段执行）。  
> **核心定位**：零 Electron、零重型 WebView、纯 Go（无 CGO）打造的全端多源影音中心——支持本地即拖即播、本地目录/多影视库、Emby/Jellyfin/fnOS/Alist/WebDAV 在线媒体库、IPTV 直播、原生弹幕与扩展生态，具备跨源聚合检索与同片多源无缝切换能力。  
> **覆盖平台演进**：
> - **Phase 1（桌面首发）**：macOS（arm64 / amd64）、Windows（amd64）、Linux
> - **Phase 2（移动端）**：Android、iOS
> - **Phase 3（客厅大屏）**：Android TV、Apple TV（tvOS）

---

## 一、 核心架构与合规铁律（Agent 必读）

### 1.1 技术栈与工程基线
| 维度 | 选型与规范 | 说明 |
| :--- | :--- | :--- |
| **仓库模块** | `github.com/xiangkunzhang/Velan` | 全新干净公开仓库，与私有仓库 `Velan-internal`（`/Users/ekko/Documents/work/gitea/Duanju/github/Velan-internal`）彻底隔离 |
| **Go 与 UI 框架** | Go `1.27.3` + `github.com/egoist/mygo v0.11.x` | **零 WebView、零 HTML/JS、零 CGO**，升级至 `v0.11.x` 以支持新版原生元素跨帧身份与后续移动端扩展 |
| **桌面播放内核** | `libmpv`（通过 `github.com/ebitengine/purego` 动态加载） | 桌面三端统一解码渲染内核；保留 `Snapshot.Epoch` 与 `eofHandledEpoch` 防自动连播跳集机制 |
| **移动/TV 播放内核** | 统一 `engine.Engine` 接口 $\rightarrow$ Android `Media3/ExoPlayer` / iOS & tvOS `AVPlayer` | 移动端不编译移植 `libmpv`，通过进程内网关输出标准 Range 206 / HLS 流喂给系统原生硬件解码器 |
| **本地数据库** | `modernc.org/sqlite`（纯 Go 无 CGO） | WAL 模式 + 读写分离双连接池（`writerDB` 单写 `MaxOpenConns(1)` + `_txlock=immediate`，`readerDB` 只读并发 `mode=ro`） |
| **流代理网关模型** | **全端统一进程内 `In-Process Gateway`** | **彻底废除 `supervisor.go` 与 `--gateway` 独立子进程**；随主进程启动 Goroutine 监听 `127.0.0.1:0`，内存级函数/Channel 通信 |
| **版本与依赖固化** | `mygo.json`（`"version"` 单一来源） + `assets/` 离线压缩依赖 | 构建与 CI 100% 离线可用 |

### 1.2 开发与分层铁律
1. **领域层纯净性**：`internal/core`、`internal/provider`、`internal/gateway` **严禁** `import github.com/egoist/mygo`，保证可脱离窗口在 `ubuntu-latest` 独立运行 `go test`。
2. **线程安全**：所有 UI 状态严格归属主线程；网络、磁盘扫描、健康探测、解码回调一律在 Goroutine 执行，通过主线程安全调度更新界面。
3. **跨帧元素规范**：`ui.Element` 仅在当前构建帧有效，严禁存入结构体或被 Goroutine 捕获；跨帧焦点与尺寸引用使用 `ui.Handle` / `v0.11.x` 原生身份机制。
4. **时区确定性**：所有涉及日期/EPG/缓存过期的测试必须显式指定时区，严禁依赖 `time.Local`。

### 1.3 开源合规边界（严禁逾越）
* **绝对禁止迁移的内容**：严禁从 `Velan-internal` 迁移 `internal/provider/online/*`（红果/野果/黄豆/黄桔/短剧岛等商业平台逆向协议）、`data/config/app_device.json` 设备凭据、或商业直播平台（B站/虎牙/斗鱼）爬虫代码。
* **壳源分离原则**：主程序不包含任何受版权保护的影视内容、内置默认商业源或 DRM 绕过逻辑；「扩展」模块作为纯粹的本地规则/脚本容器预留接口（后续调研选型后再接入）。

---

## 二、 总体分层架构（进程内网关 + 影视优先）

```mermaid
flowchart TB
    subgraph AppProc["单进程应用：Velan（全端统一生命周期）"]
        subgraph UI["UI 层（严格主线程 · 深海微澜影院风）"]
            Shell["App Shell<br/>窗口安全区 · 左侧导航 · 全局 Cmd/Ctrl+K 指挥栏"]
            Pages["核心页面<br/>首页源矩阵 · 最近播放 · 收藏 · 本地目录 · 本地库 · 在线库 · IPTV · 扩展 · 设置"]
            Detail["媒体详情页<br/>简介 · 分季 · 100集分段选集 · 同片多源切换器"]
            PlayerUI["播放舞台（首期聚焦影视）<br/>PlayerStage · 弹幕防挡层 · 多源切换 · 单/多窗与置顶小窗"]
        end

        subgraph Core["领域与调度层（纯 Go，零 UI 依赖）"]
            Registry["Source Registry<br/>多源注册 · 异步非阻塞健康探测 · 跨源聚合检索"]
            Session["PlaybackSession<br/>播放队列 · 续播 · 断流自愈 · Epoch 防跳集"]
            Danmaku["Danmaku Engine<br/>本地 XML/ASS 解析 · 轨道防重叠 · 2× 离屏字图渲染"]
            Store["Storage & Security<br/>SQLite 影视索引 · 原子 JSON 配置 · 系统原生密钥链凭据"]
        end

        subgraph Gateway["进程内流代理网关（internal/gateway）"]
            InProcGW["127.0.0.1:0 本地 HTTP Server（Goroutine）<br/>HTTP Range 206 · Header 透传 · HLS 改写 · sync.Pool 缓冲复用"]
        end

        subgraph Engine["跨端播放引擎抽象（internal/engine）"]
            DesktopMPV["桌面端：libmpv (purego)<br/>macOS NSOpenGLView / Win SW OverlayBitmap / Linux"]
            MobileNative["移动/TV 预留接口<br/>Android Media3/ExoPlayer · iOS/tvOS AVPlayer"]
        end
    end

    Shell --> Pages & Detail & PlayerUI
    Pages & Detail --> Registry
    PlayerUI --> Session --> DesktopMPV & MobileNative
    PlayerUI --> Danmaku
    Registry <-->|"内存直调 / Context"| InProcGW
    DesktopMPV & MobileNative -->|"需代理/自定义Header流"| InProcGW
    DesktopMPV & MobileNative -->|"本地文件/直链/标准M3U"| Direct["直连媒体源"]
```

---

## 三、 UX/UI 设计规范（深海微澜影院风）

### 3.1 视觉令牌（Design Tokens）

默认采用**深海微澜暗色主题**（同步支持浅色模式切换）：

* **画布与层次**：
  * 全局底层画布 `--bg-canvas`：`#0B0E14`
  * 左侧导航轨道 `--bg-sidebar`：`#10151F`
  * 卡片与源矩阵块 `--bg-surface`：`#161D2B`（悬停 `--bg-surface-hover`：`#1E273A`）
  * 播放器 HUD 浮层 `--bg-overlay`：`rgba(11, 14, 20, 0.78)` + 背景模糊
  * 极细描边 `--border-subtle`：`rgba(255, 255, 255, 0.07)`

* **品牌强调色与状态灯**：
  * 主强调色（青澜绿）`--accent-primary`：`#2DD4BF`；辅助渐变色（天际蓝）`--accent-secondary`：`#38BDF8`（构成 `135deg` 品牌流光，用于主播放按钮、进度条、激活导航指示）。
  * 在线/正常 `--status-online`：`#10B981`；探测中/弱网 `--status-warn`：`#F59E0B`；离线/凭据失效 `--status-error`：`#EF4444`。

* **排版与栅格**：
  * 时间码、延迟、码率数字强制启用等宽数字（`tabular-nums`）；原子间距 `4px` 栅格，常规卡片间距 `16px`，卡片圆角 `12px`，按钮/输入框 `8px`。

### 3.2 全局导航与单入口指挥栏

* **左侧主导航（桌面端宽 `232px`，折叠态 `64px`）**：

```text
+-----------------------------------------------+
|  [窗口安全区]  Velan · 微澜          [折叠按钮]  |
+-----------------------------------------------+
|  ● 首页          （快捷起播 + 已接入源健康矩阵） |
|  ● 最近播放      （跨源历史与续播收敛中心）     |
|  ● 收藏          （跨源收藏：剧集/单集/频道/目录）|
+-----------------------------------------------+
|  本地内容                                      |
|  ● 本地目录      （快捷书签 + 自建轻量播单）     |
|  ● 本地媒体库    （多库独立管理，自定义名称）   |
+-----------------------------------------------+
|  网络与流媒体                                  |
|  ● 在线媒体库    （Emby/Jellyfin/fnOS/Alist/WebDAV）|
|  ● IPTV          （M3U 订阅 + EPG 节目单）      |
+-----------------------------------------------+
|  生态扩展                                      |
|  ● 扩展          （合规插件容器，调研后接入）   |
+-----------------------------------------------+
|  [分割线]                                      |
|  ⚙ 设置                                   (●) | <-- 底部固定设置 + 6px 网关状态点
+-----------------------------------------------+
```

* **顶部全局单入口搜索 / 直达框（`Cmd/Ctrl + K`）**：
  * 全应用唯一搜索入口（首页不再重复放置搜索框）。
  * 输入关键词时跨所有本地库、在线库、IPTV 频道与扩展源聚合搜索；粘贴 `http(s)://` 或本地路径时自动提供 **`回车直接播放`** / **`导入为源`** 快捷动作。

### 3.3 核心页面交互规范（首期聚焦影视）

1. **首页（Launchpad & 多源状态中心）**
   * **去掉“继续观看”大卡片**（统一归入左侧“最近播放”，保持首屏清爽与隐私安全）。
   * **上半区（极速起播动作条）**：全窗口支持文件/文件夹拖放播放，提供 **`打开文件`**、**`打开文件夹`**、**`粘贴网络 URL`**（支持展开自定义 Referer/UA/Cookie）、**`添加媒体源`** 四个快捷入口。
   * **下半区（已接入媒体源矩阵）**：平铺展示用户配置的各个本地库、在线库与 IPTV 源卡片。进入首页时后台并发执行轻量非阻塞探测（超时 `2s`），右上角仅以状态灯展示在线/延迟/离线状态，**绝不弹窗阻断用户点击**；离线卡片点击可直接触发“重试 / 更新凭据”。

2. **本地目录（File Browser & 轻量播单）**
   * 左侧提供常用目录书签（支持一键固定文件夹），主区域支持列表/缩略图网格浏览，右侧可收起“临时播放队列”支持多选或整目录连续播放，底部提供“一键将当前目录转为本地媒体库”入口。

3. **本地媒体库 & 在线媒体库（多库独立与无感维护）**
   * **本地媒体库**：支持手动创建多个独立影视库（指定目录 + 媒体类型 + 自定义库名），侧边栏可展开直达。
   * **在线媒体库**：统一接入 `Emby`、`Jellyfin`、飞牛 `fnOS`、`Alist`、`WebDAV`，添加时填写**自定义显示名称**，凭据强制写入系统原生密钥链（macOS Keychain / Windows Credential Manager）。
   * **展示与维护**：影视采用 `2:3` 竖版海报墙（间距 `16px`，默认仅显示片名，悬停显示评分/4K/HDR 角标）；后台增量扫描进度以顶部微弱进度指示呈现，不阻塞浏览。

4. **聚合搜索页 & 媒体详情页（核心差异化）**
   * **聚合搜索**：同名影视自动归并不同来源，主卡片下直接列出所有命中源标签（如 `[Emby · 4K]`、`[飞牛NAS · 1080P]`），点击标签直接起播对应源。
   * **媒体详情页**：宽幅模糊头图 + `2:3` 海报 + 元数据 + 主播放按钮 + 100 集分段选集网格；内置**播放源切换胶囊栏（Source Switcher）**，支持在同片不同来源间一键无缝切换并同步当前集数与进度。

5. **影视播放页（沉浸画布 + 专业播控）**
   * 鼠标静止 `2.5s` 后自动隐藏控制层与光标，底端保留 `2px` 青蓝细进度线；弹幕层默认开启底部 `15%` 防挡字幕区；支持单/多窗口切换与精简置顶小窗；播放页支持直接切换同片其他可用来源。

6. **设置与诊断（去进程运维化）**
   * 移除所有独立子进程 PID/重启控件；系统诊断卡片仅展示**进程内流代理监听地址**（如 `127.0.0.1:54321`）、**当前端播放内核**、**`重置流代理缓存`** 按钮及**一键导出脱敏诊断包**。

### 3.4 全端系统适配约束

* **macOS**：透明无边框标题栏，左上角严格预留 `78px × 38px` 红绿灯安全区，侧边栏延伸至顶端，全屏自动隐藏顶栏。
* **Windows**：无边框自定义顶栏（高 `38px`），右上角标准风格 `—`、`□`、`×`（宽 `138px`），兼容 Win11 贴靠布局与高 DPI 整数对齐，保留 `5px` 边缘缩放热区。
* **Linux**：兼容 X11 / Wayland 与桌面环境窗口装饰，`GDK_SCALE` 缩放适配，附带 `.desktop` 文件关联视频。
* **移动端 & TV 预留**：组件间距与触控热区遵循 `≥44×44pt / 48×48dp` 规范；播放手势隔离左右边缘 `24px` 系统侧滑区；TV 端预留方向键高对比度焦点框（`2px solid #2DD4BF`）。

---

## 四、 `Velan-internal` 私有仓库资产复用与改造索引

在构建新仓库时，可直接参考或迁移 `/Users/ekko/Documents/work/gitea/Duanju/github/Velan-internal` 中的成熟代码，但必须严格执行以下分类：

| 类别 | `Velan-internal` 路径 | 迁移与改造策略 |
| :--- | :--- | :--- |
| **直接复用** | `internal/engine/mpv/` & `internal/engine/surface/` | 复用 `purego` 动态加载 `libmpv`、`Snapshot.Epoch` 防跳集、macOS `NSOpenGLView` 与 Windows `OverlayBitmap` 渲染表面 |
| **直接复用** | `internal/danmaku/` | 复用本地 XML/ASS 解析、时钟同步调度与 `2×` 离屏字图渲染，补齐底部防挡字幕区 |
| **直接复用** | `internal/provider/local/` & `internal/provider/iptv/` | 复用 `modernc.org/sqlite` WAL 双连接池增量扫描、M3U/EPG 解析与弱网回退缓存 |
| **直接复用** | `internal/provider/mediaserver/jfemby/` | 复用 Emby/Jellyfin 浏览、搜索、进度回传与流播放实现（凭据迁移至系统密钥链） |
| **直接复用** | `internal/infra/` (`store`, `cache`, `imageloader`, `logx`, `diag`, `wakelock`, `mediakeys`, `safego`) | 全部复用（含日志 10MiB×5 轮转、脱敏诊断包、macOS/Win 防休眠与 SMTC/NowPlaying 媒体键） |
| **直接复用** | `assets/` & `scripts/` | 复用固化 `libmpv` 依赖与打包脚本，新增 macOS 公证 CI 环节 |
| **核心重构** | `internal/gateway/` | **删除 `supervisor.go` 与 `--gateway` 子进程模式**，改造为进程内 `127.0.0.1:0` 服务并完善 HTTP `Range 206` |
| **全新重写** | `internal/app/` (`theme`, `shell`, `pages`, `player`) | 按本文档第三章全新实现，不照搬旧页面代码 |
| **严禁迁移** | `internal/provider/online/*`, `internal/provider/live/*`, `data/config/app_device.json` | 商业短剧/直播平台爬虫与设备凭据，**彻底剥离** |

---

## 五、 目标仓库目录结构

```text
Velan/
├── main.go                        # 单进程入口：嵌入 mygo.json，启动进程内 Gateway 与 App Shell
├── mygo.json                      # 升级至 mygo v0.11.x 元数据、窗口、文件关联与单一版本号
├── go.mod                         # go 1.27.3, mygo v0.11.x, purego, modernc.org/sqlite
├── LICENSE / THIRD_PARTY_NOTICES.md
├── docs/
│   ├── VELAN_BLUEPRINT.md         # 本文档
│   └── EXTENSION_RESEARCH.md      # 「扩展」模块调研比对（待研判后补充）
├── assets/                        # 品牌图标与固化 libmpv 压缩包
├── scripts/                       # build-macos.sh / build-windows.sh / build-linux.sh
└── internal/
    ├── core/                      # 领域模型、SourceRegistry、跨源聚合器、PlaybackSession、History/Favorites
    ├── gateway/                   # 进程内本地流代理（127.0.0.1:0, Range 206, Header 注入, sync.Pool）
    ├── engine/                    # Engine 抽象接口 + desktop libmpv/surface（预留 mobile engine 槽位）
    ├── danmaku/                   # 原生弹幕调度与渲染引擎
    ├── provider/
    │   ├── local/                 # 本地目录浏览、轻量播单与 SQLite 多影视库索引
    │   ├── mediaserver/           # Emby / Jellyfin / fnOS / Alist / WebDAV 影视接入
    │   ├── iptv/                  # M3U / XMLTV 直播频道
    │   └── extension/             # 「扩展」模块预留接口（调研阶段保持最小骨架）
    ├── infra/                     # store, cache, imageloader, keyring, logx, diag, wakelock, mediakeys, safego
    └── app/
        ├── theme/                 # 深海微澜暗色/浅色 Design Tokens
        ├── shell/                 # 窗口控制安全区、左侧导航、顶部 Cmd/Ctrl+K 全局搜索指挥栏
        ├── pages/                 # home, history, favorites, folder, locallib, onlinelib, iptv, extension, detail, search, settings
        └── player/                # 影视沉浸播放舞台、多源切换器、弹幕层、单/多窗与置顶小窗
```

---

## 六、 分阶段实施路线图（供 Antigravity 依次执行）

### Milestone 1：仓库骨架、`mygo v0.11.x` 升级与基础设施就位

* 初始化 `Velan` 仓库，配置 `mygo v0.11.x` 依赖与深海微澜 `theme` 色板。
* 迁移并验证 `internal/infra`、`internal/engine`（桌面 `libmpv` + `surface`）与 `internal/danmaku`，确保 `go test -race ./...` 在无窗口环境下通过。
* 实现系统原生密钥链封装 `internal/infra/keyring`（macOS Keychain / Windows Credential Manager / Linux 回退）。

### Milestone 2：进程内流代理网关（In-Process Gateway）

* 实现 `internal/gateway`：进程启动时在 Goroutine 中监听 `127.0.0.1:0`，提供内存级注册路由、自定义 HTTP Header 注入、完整 HTTP `Range 206` 响应与上游请求 `Context` 级联取消。
* 编写网关并发拉流、Range 拖动与连接关闭资源回收单元测试。

### Milestone 3：全局外壳与核心导航实现

* 实现桌面三端窗口安全区（macOS 红绿灯避让、Windows 右上角控制按钮与 Snap 兼容、Linux 窗口适配）。
* 实现定稿版左侧导航栏（`首页 / 最近播放 / 收藏` | `本地目录 / 本地媒体库` | `在线媒体库 / IPTV` | `扩展` | 底部 `设置 + 6px 网关状态点`）与顶部唯一 `Cmd/Ctrl + K` 全局搜索/URL 直达框。

### Milestone 4：影视多源接入（本地 + 在线媒体库 + IPTV）

* **本地目录与本地媒体库**：实现快捷书签、文件夹浏览、轻量播放列表及多独立影视库 SQLite 增量索引。
* **在线媒体库**：迁移 Emby / Jellyfin 适配器并新增飞牛 `fnOS`、`Alist`、`WebDAV` 影视浏览与播放接入（自定义名称 + 密钥链存凭据）。
* **IPTV**：迁移 M3U 与 XMLTV 节目单浏览与频道播放。
* **首页源矩阵**：实现首页快捷起播区与已接入源卡片矩阵（含后台非阻塞并发健康探测状态灯）。

### Milestone 5：跨源聚合搜索、详情多源切换与沉浸播放体验

* 实现全局搜索跨源归并展示（同片展示多来源标签并支持直接点播）。
* 实现影视详情页（100 集分段选集 + 同片播放源切换器）与沉浸播放舞台（`2.5s` 自动隐藏、底部细进度线、防挡字幕弹幕、多源热切换、单/多窗与置顶小窗）。
* 扩展占位页落位（等待 `EXTENSION_RESEARCH.md` 调研结论后接入）。

### Milestone 6：稳定性压测、桌面打包公证与全端延伸准备

* 完成设置与诊断页（去子进程运维化，保留代理地址、缓存重置与脱敏诊断包导出）及应用内更新检查。
* 执行 **4 小时连续播放内存与 Goroutine 稳定性压测**；配置 GitHub Actions 三端构建与 macOS Apple Developer ID 签名公证，发布公开版 `v1.0.0`。
* 基于已抽象的 `engine.Engine` 与进程内 `Gateway` 推进 **Phase 2（Android Media3 / iOS AVPlayer）** 与 **Phase 3（Android TV / Apple TV）**。
