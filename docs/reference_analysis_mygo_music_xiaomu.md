# 参考项目解析：MyGO-Music 与 小幕 Xiaomu → Velan 取舍

> 范围：只读分析 `archive/velan-third/` 下两个项目的源码，未改动 Velan 代码。以下均来自实际文件。

## 0. 先说两个红线

| 项目 | 协议 | 对 Velan（MIT）的含义 |
|---|---|---|
| mygo-music | **AGPL-3.0** | **不能拷贝代码**，只能借鉴思路后自行实现（含插件宿主、灵动岛）。 |
| xiaomu-desktop | MIT | 可复用代码，保留版权声明即可。 |

另一条合规线：小幕内含 `internal/fongmi`、`internal/drpy`、`internal/xbpq`、`internal/pdfh`（QuickJS 运行 FongMi/TVBox 站点爬虫脚本，共约 1.8k 行 + `pan` 网盘解析 4.2k 行）。这是它"导入自备 TVBox 配置"的能力来源，**与 Velan 的"零内置商业平台接口"立场冲突风险高，建议不引入**；Velan 的"扩展"应走 mygo-music 式的**权限沙盒插件**，而不是内置爬虫解释器。

## 1. MyGO-Music（4.2 万行 Go）

### 1.1 值得借鉴

**① 能力探测式 Source 抽象**（`internal/music/music.go`、`app/sources.go`）
- `Source` 接口很宽，但每个源通过 `Can("search"|"like"|…)` 同步声明能力；UI 在首帧前探测一次 `probeCaps`，**不支持的入口直接隐藏**，而不是点了再报错。
- 每个源有独立 `library` 状态容器，异步回包按源 id 落位，切源后回来仍在。
- → Velan 现在 `fnos/alist/webdav/jfemby` 是各写各的 client，`shell/search.go`、`onlinelib.go` 里有大量 `switch Kind`。应抽 `core.MediaSource` + `Can()`，把"搜索/浏览/解析播放/收藏/续播"统一，省掉分支并让首页/命令栏自动按能力渲染。

**② 插件系统**（`internal/plugin/`，约 4.2k 行）
- 目录 + `plugin.json`（`id/main/minAppVersion/permissions`），每个插件**独立 JS 运行时**，函数名即能力名（`search`、`playlist`…），没导出就是不支持。
- 权限显式声明：`network` 域名白名单（支持 `*.example.com`）、`process` 可启动程序白名单；`fetch` 只能访问声明的域；`host.spawn` 需用户授权。
- 稳定性护栏：`callTimeout 30s`、`stuckAfter 1s` 卡死检测、`memoryLimit 256MB` 超限重启；错误码 `signIn/setup/unavailable/unsupported` 驱动 UI 引导。
- 安装：从 GitHub 最新 release（或 zip/本地目录）安装，限制 `maxArchive 1GB / maxUnpacked 2GB / maxFiles 50000`，`.origin.json` 记录来源，**先下载校验成 `Pending`，用户确认权限后才安装**。
- 发现：GitHub topic `mygo-music-plugin` 即社区商店（`community.go`），零后端。
- → 这正是 Velan「扩展」页的合规落地方式：宿主只提供沙盒与权限，不内置任何站点。可对齐 `plugins/mygo-plugin`（moejs 沙盒）推荐，topic 用 `velan-extension`。

**③ 灵动岛 / Notch**（`app/ui_notch.go`、`notch_darwin.go`）
- 独立 `Panel` 窗口：无边框、透明、不抢焦点、置于菜单栏之上；窗口常驻，**形状**在 `target()` 里按状态动画（空闲=刘海大小 → 有歌曲=两翼显示封面/电平 → 指针悬停=展开完整播放器；无刘海屏则隐藏直到鼠标顶到屏幕上沿）。
- 省电：只在 Notch 开启或"问候"期才订阅指针移动（`watch`/`unwatch`），静止时零开销；点击在不绘制区域穿透（`SetIgnoreMouseEvents`）。
- 首次播放时 `greet()` 弹一次 7 秒并提供"保留"按钮（`NotchGreeted` 持久化），是很好的**功能发现**手法。
- → Velan 已有 mini 小窗；可演进为"播放灵动岛"（仅 macOS，其他平台回退 mini）。优先级低，且需重新实现（AGPL）。

**④ 工程纪律**：`AGENTS.md` 的测试原则（只测会坏的行为、`fakeSource`、`MM_FRAMES` 截图帧测试、`perf_test.go` 帧预算防空闲重绘）、`i18n` 包、`CHANGELOG/RELEASING`。Velan 的 `harness` 可补帧预算测试。

### 1.2 不适用
音乐域逻辑（歌词、播客、电台、语音 sherpa、账号 web 登录）与影视无关；其 mygo 版本为 v0.9.0，落后于 Velan 的 v0.11.1。

## 2. 小幕 Xiaomu（7.9 万行 Go，MIT）

> 订正一点：小幕走的是 `arixbit/mygo-player`（**libmpv** 后端，无 libmpv 回退系统播放器），并非仅 AVPlayer，与 Velan 底座一致。

### 2.1 最值得移植（MIT，可直接参考代码）

| 优先 | 能力 | 实现要点（源文件） | Velan 现状 |
|---|---|---|---|
| P0 | **无画面/卡缓冲 30s 检测** | `playback_recovery.go`：`playbackWait.check` 只统计"连续等待"（暂停/正常播放都复位），未就绪→"等待画面超过 30 秒"，就绪但进度不推进→"缓冲超过 30 秒"，提示**重试/换线路**。 | 无。`onMPVSnapshot` 只处理 `Error`。可直接移植到 `player`。 |
| P0 | **路由换线（routeWalk）** | `playback_failover.go`：点"播放某集"失败后最多 `routeWalkMax=3` 跳，先换同源下一线路，再换其他已知来源；已试集合去重；**显式点具体线路不换**；需鉴权错误不换；换后同集续进度。 | Velan 有 `Session.HandleFailure(lineIdx)` 单源多线路，**没有跨来源换源**。聚合搜索已有 `SourceHit`，正好接上。 |
| P0 | **来源记忆：解析成功 ≠ 实播成功** | `source_memory.go`：只存站点+影片 id+线路名，**绝不存会过期的媒体 URL**；`sourcePlaybackRecord` 记 `Successes/Failures/ConsecutiveFailures/LastSuccess`，上限 200 条；"实播"由 `observeSourcePlayback` 在真正出画后写成功。 | 无。多源同片（Emby + fnOS + 本地）场景价值大。 |
| P1 | **按剧片头/片尾跳过** | `series_skip.go`：按剧名键（本地目录用 `local-dir:<dir>` 键）保存秒数，两端独立可置 0，`Enabled` 总开关，上限 3600s，片尾仅在"开启自动下一集且有下一集"时生效。 | 无。`core.Settings` 加一张表即可。 |
| P1 | **播放结束判定兜底** | `auto_next.go`：距结尾 ≤250ms 且静止 ≥2s 才算结束（HLS 末尾不触发 EOF 的保护）。 | Velan 仅依赖 `snap.EOF`，HLS 直播回看/部分源可能漏切下一集。 |
| P1 | **键盘防呆** | `keyboard.go`：输入框/弹窗优先，单键命令不抢文本编辑；`Esc` 先关联想词→再离开输入→最后才返回；全屏 `Esc` 只退全屏不返回。直播/未知时长不快进；长按→键 2x 临时倍速。 | Velan 快捷键由 `player` 统一处理，缺这套优先级与长按倍速。 |
| P1 | **有界并发与取消域** | `source/budget.go`：`BackgroundLimit=4 / InteractiveLimit=10 / ScriptLimit=4` 三个信号量；`WithCancelScope` 让同一次搜索里被取消的 worker 释放的槽位不会被同域 worker 抢占。 | `core.AggregateSearch` 对 adapter 无上限并发、无缓存。 |
| P1 | **搜索缓存与冷却** | `library/search_cache.go`：`TTL 10min`、站点失败冷却 `30s`、`256` 条/`8MB` 预算，新鲜结果即使站点被冷却仍可用，手动刷新时**整体替换缓存**防旧 worker 回填。 | 无。 |
| P1 | **代理会话与凭据限源** | `proxy/session.go`：每次播放一个 `/s/<id>/<filename>` 隔离会话，自带 headers / Range 预取 / **URL 过期刷新回调**；`boundHeaders` 把 `Authorization/Cookie/X-Emby-Token` **只发给注册时的 origin**，Referer/UA 才全局携带。 | Velan 网关已有 `/s/<token>`，建议补"凭据绑定 origin"（防重定向泄露 token）与 `Refresh` 回调（Alist/网盘直链会过期）。 |
| P2 | 追剧提醒、`continue_watching`、同目录连播/本地海报（`localart`）、字幕在线匹配（`subtitle.go`）、弹幕多源匹配（`internal/danmaku` 2.6k 行） | 均为成熟模块 | Velan 已有 danmaku 包，可对照补匹配策略。 |
| P2 | `docs/mygo-workarounds.md` | 登记"为 MyGo 缺能力做的绕路 + 升级体检 4 步 + Dependabot 监控 mygo" | Velan 应建同类文档，升级 mygo 时先删绕路。 |
| P2 | **发布与上手文档** | README/FAQ 写清 macOS `xattr -d com.apple.quarantine`、Windows SmartScreen；DMG/ZIP 分架构、`SHA256SUMS`、`install.sh`、`.deb/.rpm`。 | Velan 尚无。 |

### 2.2 与 Velan 的刻意差异（保持）
- 小幕：动态页面取流靠**临时 WKWebView 嗅探**（`sniff.go`）+ QuickJS 脚本；Velan：进程内网关 + 零 CGO + 7 端可演进 → **不引入 WebView 嗅探**（移动/TV 端不可用）。
- 小幕首页是"继续观看/追剧/热榜"；Velan 首页按蓝图只做"极速起播 + 源矩阵"，历史收敛到「最近播放」。
- 小幕无 fnOS/WebDAV/多本地库；这是 Velan 的差异化。

## 3. 建议路线（按收益/成本）

```mermaid
flowchart LR
  A["P0 播放容错闭环<br/>30s 卡顿检测 + routeWalk 跨源换源 + 来源记忆"] --> B["P1 播控体验<br/>片头片尾跳过 + 结束兜底 + 键盘优先级/长按倍速"]
  B --> C["P1 搜索与并发<br/>并发预算 + 搜索缓存/冷却 + 代理凭据绑定 origin"]
  C --> D["P1 能力探测式 MediaSource 抽象<br/>消除 Kind switch"]
  D --> E["P2 扩展中心：权限沙盒插件宿主<br/>(自实现，勿拷 AGPL)"]
  E --> F["P2 灵动岛 / 发布文档 / workarounds 台账"]
```

**不做**：fongmi/drpy/xbpq 爬虫引擎、`pan` 网盘解析、WebView 嗅探。

## 4. 需要你拍板
1. 是否按上述 P0 先做"播放容错闭环"（改动集中在 `player`/`shell`，可复用小幕 MIT 代码思路，风险低）？
2. 「扩展」是否定调为 **mygo-music 式权限沙盒插件**（自己实现、不内置站点），而不是 TVBox 兼容？
3. 灵动岛是否立项（仅 macOS、低优先级）？
