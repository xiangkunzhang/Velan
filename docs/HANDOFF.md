# 新会话交接文档（Velan 开源版）

> 本交接文档用于在新会话（以 `/Users/ekko/Documents/work/gitea/Duanju/github/Velan` 为工作区）中无缝接续开源版 **Velan** 的开发工作。当前旧会话保留用于 `Velan-internal` 私有版的日常维护。

---

## 1. 当前工作区与仓库状态

- **开源版新仓库本地目录**：`/Users/ekko/Documents/work/gitea/Duanju/github/Velan`
  - 已完成 `git init -b main`，**尚未关联 GitHub `origin` 远程地址**。
  - 工作区里有大量**未提交**的改动（2026-12-06 这一轮：仓库拆分、路由常量、
    孤儿页面收编、亚克力材质落地）。**先读 `docs/STATUS.md`**，那一份记录了
    现在代码是什么样、哪些事明确没做。
- **私有版参考仓库目录**：`/Users/ekko/Documents/work/gitea/Duanju/github/Velan-internal`
  - 已同步远程地址为 `git@github.com:xiangkunzhang/Velan-internal.git`，仅供按需检索和迁移合规模块，**不可将 `Velan-internal` 的商业平台代码带入新仓库**。
- **本地 Go 工具链环境**（macOS）：
  ```bash
  export GOPATH="/Users/ekko/Documents/work/gowork"
  export PATH="/usr/local/opt/go/bin:$GOPATH/bin:/usr/bin:/bin"
  ```
  - 仓库根的 `go.work` 把主模块和 `cmd/harness` 子模块放在一起；CI 里所有
    步骤都显式 `GOWORK=off`，单独构建 `cmd/harness`。

---

## 2. 已就位的设计与规划文档

位于 `/Users/ekko/Documents/work/gitea/Duanju/github/Velan/docs/`：

1. **`docs/VELAN_BLUEPRINT.md`**（唯一工程基准与实施蓝图）
   - 固化技术选型：`Go 1.27.3` + `mygo v0.11.x`（零 WebView / 零 CGO）+ 桌面 `libmpv`（`purego`）+ `modernc.org/sqlite` + 全端统一进程内 `In-Process Gateway`。
   - 明确开源合规边界与 `Milestone 1 ~ 6` 实施路线图。
2. **`docs/UI_UX_DESIGN.md`**（全端 UX/UI 详细规范）
   - 深海微澜暗色影院主题（`#0B0E14` + `#2DD4BF` / `#38BDF8`）、左侧主导航 + `⚙ 设置 + 6px 网关状态点`、顶部唯一 `Cmd/Ctrl + K` 指挥栏、首页极速起播 + 源健康矩阵、去进程运维化设置诊断、移动端前后台交互规范。
3. **`docs/ROADMAP.md`**（长期演进与 7 平台全端发布规划）
   - Phase 1 桌面三端（V1.0） -> Phase 2 手机双端（V1.1） -> Phase 3 客厅大屏双端（V1.2）及推广节奏。
4. **`docs/INTERNAL_REFERENCE.md`**（`Velan-internal` 资产复用对照表）
   - 精确列出可直接复用（`engine/mpv`、`engine/surface`、`danmaku`、`provider/local`、`provider/mediaserver/jfemby`、`provider/iptv`、`infra/*`、`scripts/`、`assets/`）、需重构（`gateway` 进程内化、`app/*` UI 重写）以及严禁迁移（`provider/online/*`、`provider/live/*`、`app_device.json`）的目录清单与历史踩坑记录。
5. **`docs/STATUS.md`**（**当前状态的唯一权威**，2026-12-06 起）
   - 这一轮做了什么、视觉上变了什么、**哪些事明确没做**（网关没接播放、跨源
     failover 没做、Linux 材质没实机验证、扩展中心还是占位）。
6. **`docs/EXTENSION_RESEARCH.md`**（「扩展」模块选型结论）
   - 声明式规则包优先、WASM 计算组件次之；Lua / JS 解释器方案被否。

---

## 3. 新会话开局待办（按顺序执行）

1. **关联公开仓库远程地址**（待用户在 GitHub 建好 `xiangkunzhang/Velan` 后提供地址）：
   - 执行 `git remote add origin <GitHub_URL>`。
   - 补齐仓库基础文件：`README.md`、`README.zh-CN.md`、`LICENSE`、`THIRD_PARTY_NOTICES.md`、`.gitignore`。
2. **启动 Milestone 1（来自 `docs/VELAN_BLUEPRINT.md`）**：
   - 初始化 `go.mod`（`module github.com/xiangkunzhang/Velan`，升级 `github.com/egoist/mygo` 至 `v0.11.x`）与 `mygo.json`。
   - 从 `Velan-internal` 按 `docs/INTERNAL_REFERENCE.md` 边界迁移并验证：
     - `assets/`、`scripts/`
     - `internal/infra/`（`store`、`cache`、`imageloader`、`logx`、`diag`、`wakelock`、`mediakeys`、`safego`）
     - 新增 `internal/infra/keyring/`（macOS Keychain / Windows Credential Manager / Linux 回退）
     - `internal/engine/mpv/`、`internal/engine/surface/`、`internal/danmaku/`
   - 搭建 `internal/app/theme/`（深海微澜 Design Tokens）并保证 `go test -race ./...` 在无窗口环境下通过。
3. **继续按 `Milestone 2 ~ 6` 推进**（`In-Process Gateway` -> 全局外壳与导航 -> 多源接入 -> 聚合搜索与沉浸播放 -> 压测与发版）。
