# Velan 长期演进与全端发布规划

> **最终目标**：合法合规地保留项目价值并对外推广，实现全端 7 平台发布（Windows / macOS / Linux / Android / iOS / Android TV / Apple TV）。

当前的待办清单与 **“合规开源推广 + 全端 7 平台发布”** 的目标结合起来，必须做一次**优先级重排与架构收敛**。

如果按照所有待办项平均用力，战线会拉得太长（尤其是 Apple TV 与桌面零拷贝细节）。最合理的策略是：**先收敛出一个可公开推广的合规 V1.0 桌面+移动基线，再以 TV 端大屏交互收尾**。

---

## 一、待办清单的战略级重排（做什么 / 缓做什么）

### 1. 立即提升为 P0（直接决定合规推广与用户留存）

- **合规剥离 + 飞牛 fnOS / Alist / WebDAV 接入**：
  - **为什么是 P0**：剥离特定短剧平台解析后，Velan 对外推广需要硬核的合法媒体源支撑。**WebDAV / Alist / 飞牛 fnOS 直连**（配合已有的 Emby / Jellyfin、IPTV、本地视频与弹幕）是 NAS 玩家和影音用户的刚需，能立刻把 Velan 塑造成“轻量级全能网盘/NAS 影音播放器”。
- **系统级凭据存储（Windows Credential Manager / macOS Keychain）**：
  - 接入 WebDAV、Alist、Emby/Jellyfin 后，用户会保存大量服务器账号密码或 Token。明文存 SQLite 会被安全审查诟病，直接调用系统原生密钥链（配合 Linux `Secret Service` / 加密兜底）是公开软件的基本信任底线。
- **macOS Apple Developer ID 签名与公证（Notarization）**：
  - 没有公证的 `.dmg` 在 macOS 上会直接触发“已损坏，无法打开”拦截，严重劝退首批体验用户。这是桌面端对外发布前必须打通的 CI 环节。

### 2. 降级为 P1（V1.0 首个公开版发布后迭代）

- **`mygo.Updater` 应用内更新提示**：初期发版先通过 GitHub Releases + README 下载引导跑通首批种子用户，第二版再接入 `mygo.Updater` 的增量/差量更新，避免卡住首版上线时间。
- **4 小时连续播放压测**：这是商业级稳定性的核心指标（重点排查本地 HTTP 代理网关的内存泄漏、Goroutine 堆积以及长视频播放时的解码器句柄释放），应在核心功能冻结后、发正式版前作为发版门禁（Release Gate）执行。

### 3. 暂缓或按需处理（P2，不要阻塞主线）

- **Linux 软件渲染版适配**：Linux 桌面用户普遍有基础 OpenGL/Vulkan 驱动，仅在极少数虚拟机或老旧核显下需要 `LIBGL_ALWAYS_SOFTWARE=1` 兜底，写进文档 FAQ 即可，无需专门维护独立构建变体。
- **Windows D3D11 零拷贝进阶**：目前 `libmpv` 默认硬解（`hwdec=auto-safe`）在 1080P/4K 下 CPU 占用已经很低，属于锦上添花的极致优化，留到后期再做。

---

## 二、7 大平台全端发布路线图（PC / Mac / Linux / Android / iOS / Android TV / Apple TV）

这 7 个平台在底层技术上可以归并为 **3 组工程交付物**，不需要写 7 套代码：

### 第一梯队：桌面三端（Windows / macOS / Linux）—— V1.0（立即发布）

- **架构现状**：`mygo` 原生 UI + `libmpv` + 纯 Go 业务/代理核心，已基本成熟。
- **交付关键**：完成 WebDAV/Alist/fnOS 接入、系统密钥链存储、macOS 公证以及 4 小时播放压测后，即可在 GitHub 正式打 `v1.0.0` Tag 发布。

### 第二梯队：手机双端（Android / iOS）—— V1.1（紧随其后）

- **共享底座**：
  - 纯 Go 业务层（`core`、`gateway` 进程内模式、`danmaku`、`sqlite`）100% 跨端编译为原生库（Android `libmygoapp.so`，iOS `XCFramework`）。
  - 播放器抽象层 `engine.Engine` 分别桥接 **Android Media3 (ExoPlayer)** 与 **iOS AVPlayer**（确保本地网关完整支持 HTTP `Range 206` 和标准 HLS/MP4 输出，以保证两端 Seek 丝滑）。
- **注意**：iOS 端建议同步配置 `Keychain` 共享接口（与 macOS 同一套 Security Framework 逻辑），一次解决苹果全家桶的凭据安全存储。

### 第三梯队：客厅大屏双端（Android TV / Apple TV）—— V1.2（独立 TV 交互适配）

电视端最大的难点不在编译，而在**遥控器焦点导航（D-Pad Focus）**，不能直接把手机触摸 UI 扔到电视上：

| **平台**            | **底层编译与渲染路径**                                       | **核心适配工作量**                                           |
| ------------------- | ------------------------------------------------------------ | ------------------------------------------------------------ |
| **Android TV**      | **直接复用 Android APK（零额外打包成本）**                   | Android TV 本质就是带遥控器的 Android 系统，Media3/ExoPlayer 原生就是为 Android TV 设计的。只需在 `AndroidManifest.xml` 增加 `LEANBACK_LAUNCHER` 声明，并在 Go UI 层为控件补全**方向键焦点高亮（Focus Ring）与确认键事件**，即可实现手机与电视单包通用。 |
| **Apple TV (tvOS)** | **Go 核心编译为 tvOS `XCFramework` + 原生 SwiftUI / TVUIKit 壳 + `AVPlayer`** | **关键踩坑预警**：官方标准 `gomobile` 默认不支持 `tvOS` target（需使用社区维护的 `gomobile-tvos-fork` 或自定义 `GOOS=ios` + tvOS SDK Clang 交叉编译出 `arm64` 静态库/XCFramework）；同时 `mygo` 框架的原生窗口层目前主要面向桌面与移动端，**Apple TV 端强烈建议采用“纯 Go 业务静态库 + 原生 SwiftUI 壳 + 系统原生 `AVPlayer`”**，这样既能完美获得苹果官方的焦点引擎（Focus Engine）与遥控器滑动手势体验，也能顺利通过 tvOS App Store 审核。 |

---

## 三、对外推广与开源运营的落地节奏建议

1. **仓库净化与定位重塑（本周执行）**：
   - 建立干净的开源仓库，确立清晰定位：**“Velan（微澜）—— 零 Electron、零重型 WebView 的纯 Go 全平台影音中心，原生集成 Emby / Jellyfin / fnOS / WebDAV / Alist / IPTV 与实时弹幕”**。
   - 制定干净的《自定义扩展源开发规范》（仅附带公开测试流示例），既保留极客可玩性，又彻底规避版权与合规风险。
2. **分阶段引流传播**：
   - **第一波（V1.0 桌面版上线）**：在 **V2EX（分享创造节点）、GitHub Trending、少数派、掘金** 发布技术解析长文，重点突出“纯 Go 原生渲染的低内存占用 + 跨平台播放 + 弹幕 + Emby/Alist/fnOS 直连”，先收割第一批 NAS 玩家与 Go 开发者 Star。
   - **第二波（V1.1 手机端 + Android TV 上线）**：主打“全端配置同步 / 手机电脑电视一个软件通吃”，在影音发烧友与 NAS 社群（如飞牛 fnOS 社区、恩山无线论坛）推广，形成口碑裂变。
   - **第三波（V1.2 Apple TV 上线）**：Apple TV 生态对优质免费/开源播放器（Infuse 平替）需求极度旺盛，一旦上架 TestFlight 或 App Store，极易获得自发传播。

---

## 四、串行推进节奏

1. **建立干净的开源仓库基线**：确立合规 README、全新 UI/UX 规范与扩展源标准。
2. **集中精力打通移动端架构与核心接入**：按 `Media3/ExoPlayer` 跑通 Android 播放与进程内网关，同时补齐 `fnOS / WebDAV / Alist` 和系统密钥链。
3. **完成桌面三端发版准备**：落实新版 UI/UX 重构、接入 macOS 公证、跑通 4 小时连续播放压测，发布 **V1.0 桌面正式版**并启动第一波社区推广。
4. **收尾 iOS 与双 TV 端**：在 Android 跑通的基础上顺势接入 iOS `AVPlayer` 与遥控器焦点适配，完成全端 7 平台闭环。
