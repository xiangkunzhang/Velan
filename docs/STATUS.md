# Velan 当前状态（2026-12-06）

这份文档记录**现在这份代码是什么样**，以及**哪些事情明确不在这一轮里**。
下一轮接手的人先读它，再读 `docs/VELAN_BLUEPRINT.md`。

---

## 1. 这一轮做了什么

### 1.1 仓库结构

- `cmd/harness` 变成**独立子模块**（`cmd/harness/go.mod`），主模块不再依赖
  `github.com/auron-labs/mygo-mcp`。
- 根目录新增 `go.work`（`use (. ./cmd/harness)`），本地开发两个模块一起编译。
- CI 全部步骤显式 `GOWORK=off`，并单独加了一步 `cmd/harness` 的构建。
- 仓库根那个 34MB 的 `harness` 二进制删掉了；`.gitignore` 现在挡住
  `/harness`、`/cmd/harness/harness`、`/go.work.sum`。

### 1.2 路由常量（原来 6 个是错的）

`internal/app/shell/nav.go` 里的常量以前和真正在跑的路由对不上：

| 常量 | 以前 | 现在 |
|---|---|---|
| `RouteFolder` | `/folder` | `/local` |
| `RouteLocalLib` | `/locallib` | `/local-lib` |
| `RouteOnlineLib` | `/onlinelib` | `/online-lib` |
| `RouteExtension` | `/extension` | `/extensions` |
| `RoutePlayer` | `/player` | `/play` |
| `RouteViewer` | `/viewer` | `/image` |

现在 `app.go` 的路由 switch、`routeTitle`、侧栏、搜索全部引用同一批常量，
**再也不可能各自漂移**。侧栏改成遍历 `SidebarGroups()`，不再手写一份。
`internal/app/shell/nav_test.go` 是回归闸：侧栏里每个路由都必须真的命中
router 的某个分支，且 `routeTitle` 必须有对应条目。

### 1.3 孤儿页面收编

`internal/app/pages/{folder,favorites,iptv}` 三个包**没有任何引用**，是上一轮
重构留下的尸体。它们的功能已经分别在别处实现了，但实现缺了东西：

- `pages/folder` → 收进 `internal/app/pages/list/file_browser.go`：
  - 左侧书签栏 + 「固定当前目录」（持久化到 `core.Settings.Bookmarks`）
  - 右侧可收起的临时播放队列（入队 / 出队 / 播放）
  - 路径输入框（回车跳目录）
  - 「转为本地媒体库」→ 接 `local_lib.go` 现有的建库流程
- `pages/favorites` → 收进 `internal/app/pages/list/poster_grid.go`：
  分类筛选（全部 / 影视剧集 / 直播频道 / 目录与歌单），按 `core.Kind` 分。
- `pages/iptv` → `internal/app/pages/list/channel_list.go` 已经更完整。

三个包删掉了。

### 1.4 亚克力材质落地

`internal/acrylic` 是 `mygo-acrylic` skill 资产的一份拷贝（偏离见
`internal/acrylic/README-velan.md`）。这一轮把它接进整个 app 层：

- **窗口**：三端统一走 `theme.ApplyAcrylicWindow` → `acrylic.Window`。
  Linux 保留不透明窗口（X11 没有材质可合成，透明无边框窗口会画黑底）。
- **三层结构**：窗口底 = `acrylic.Ground`（材质 + 品牌色薄纱），侧栏直接坐在
  窗口底上不铺底，右侧工作区 = `acrylic.Card`（唯一的不透明层，透明度可调）。
- **主题跟随**：`applyThemeMode()` 现在同时调 `mygo.Theme.SetSource`（Go 侧）
  和 `acrylic.SetAppearance`（原生材质侧）。以前只调前者，深色 app 会配一块
  浅色材质。
- **控件**：所有控件换掉了 mygo 自带皮的（`ui.Button` / `ui.SearchField` /
  `ui.Segmented` / 裸 `ui.TextInput`）。页面只认 `internal/app/theme/kit.go`
  这一层适配，不再直接 import `internal/acrylic`。
- **洗色阶梯**：`theme.Palette` 加了 `WashHover / WashChip / WashSelected /
  WashKbd`，页面统一引用。
- **设置项**：外观区加了「亚克力不透明度」（30%~100%）和「亚克力模糊」
  （无 / 柔和 / 标准 / 强力）。改模糊 → `win.SetVibrancy()` + `Invalidate()`；
  改透明度 → `Invalidate()`。
- **守则测试**：`internal/app/guard` 扫 `internal/app/**`，页面层不许出现
  不透明层色（`pal.Surface` / `pal.BgCanvas` / `pal.Acrylic.Ground` …），
  也不许用自带皮的框架控件。测试自带反向用例：塞一处违规进去必须被报出来。

### 1.5 视觉变化（要知道）

- **主按钮不再用 135° 青色渐变**，改成实心强调色。渐变是品牌的一部分，但
  亚克力材质系统里实心强调色才是一致做法。强调色本身没变（`#2DD4BF`）。
- **面板不再铺实底**，改成「透明 + 发丝边」。控件静息底改成 `WashChip`
  （半透明），悬停 `WashHover`，选中 `WashSelected`。
- **侧栏不再有独立底色**，直接坐在窗口底上。

---

## 2. 明确不在这一轮里的事

这些是**知道有问题、这轮没做**的，写下来免得下一轮重新踩。

### 2.1 网关跑着，但没接上播放

`a.startGateway()` 会起进程内流代理，但**播放链路一次都没走它**：
`internal/gateway` 之外没有任何 `RegisterStream` / `RegisterHandler` 调用，
mpv 拿到的还是裸 URL。

这意味着网关的 Range 206、Header 注入、连接池、`sync.Pool` 全是空转。
修它要定 `core.PlaySource` 的 header / origin 绑定设计 —— 那是下一轮的
主题，不该顺手改。

### 2.2 播放容错没有跨源兜底

`core.HandleFailure` 只在**同一个 source 的 lines 之间**轮换：

- 没有跨源 failover（一个源全挂不会换到另一个源）
- 没有卡住 / 缓冲超时
- 没有源健康度记忆（`core/sources.go` 的注册表没接进播放决策）

`core.AggregateSearch` 是无上限 goroutine 扇出，没有缓存、没有冷却。

`docs/reference_analysis_mygo_music_xiaomu.md` 里有更细的 P0 清单。

### 2.3 播放器的 HUD 没迁

`internal/app/player/stage.go` 直接画在视频表面上，那边的实色是「画在画面上」
的 chrome，不是卡片上的控件。这轮不动（P1）。

`internal/app/player/audio_stage.go` 已经迁了（它画在卡片上）。

### 2.4 Linux 的材质没在实机验证过

`acrylic.Window` 会把 `Transparent` 设成 true。Linux 分支把它改回 false 是
**保守做法**，不是验证过的结论。真正上 Linux 之前要在实机看一眼。

### 2.5 `theme.ApplyPreset` 还是空函数

`Settings.ThemeName` 会持久化，`app.go` 也会消费它，但 `ApplyPreset` 什么
都不做。主题预设是占位。

### 2.6 扩展中心还是占位页

`internal/provider/extension` 只有 25 行的契约骨架，页面渲染的是空清单。
选型结论见 `docs/EXTENSION_RESEARCH.md`。

---

## 3. 怎么跑验证

```bash
# 全量
go build ./... && go vet ./... && go test -race ./...

# 材质守则
go test ./internal/app/guard/...

# 亚克力压力截图（写到 $TMPDIR/velan-acrylic/）
SHOT=1 go test ./internal/app/shell/ -run TestAcrylicStressShots
```

`SHOT=1` 那组把窗口底换成品红、卡片拧到 30% 透明度，逐路由拍一张：凡是
「该透的地方没透」的，面板就是一块实心挡板。正好相反的一组（正常外观）
也在同一个目录里，可以对着看。

---

## 4. 下一轮的建议顺序

1. 网关接进播放（2.1）—— 这是「本地流代理」这条产品线成立的前提。
2. 跨源 failover + 源健康记忆（2.2）。
3. Linux 实机验证材质（2.4）。
4. 扩展中心落地（2.6）。
