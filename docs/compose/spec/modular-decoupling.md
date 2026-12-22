---
feature: modular-decoupling
status: delivered
updated: 2026-12-22
source: feature/beetclip-v1
---

# 代码级解耦与功能分包

## Report

### What was built

在保持单进程、单 exe、不改功能与发布方式的前提下，把原约 1794 行的 `beetclip/main.go` 拆成清晰包边界：

| 包 | 职责 |
|---|---|
| `internal/appcore` | 应用状态、业务动作、分页、插件/语言薄封装 |
| `internal/history` | 历史面板 + 懒创建快速选择窗 |
| `internal/favorites` | 收藏面板与收藏编辑 |
| `internal/settings` | 设置面板与插件设置对话框 |
| `internal/shell` | 主窗口框架、标签切换、面板路由 |
| `internal/ui/card` | 历史/收藏共享卡片、图标、缩略图 |
| `internal/keytoast` | Ctrl+C/V/Z/S 玻璃按键提示 |
| `internal/plugin` | sidecar 二进制发现与环境纯工具 |
| `internal/i18n` | 语言候选/标签/重载纯工具 |
| `beetclip/main.go` | 组合根（约 369 行） |

依赖方向：`main` → 面板 → `appcore` → 工具包/`store`/`search`；`appcore` 不 import UI 面板。

### Verification

- `go build ./...` — 通过
- `go vet ./...` — 通过
- `go test -count=1 -timeout 90s ./...` — 全部通过
- 独立评审（`37fb576`）：`request-changes`，1 个 major（懒创建 QuickPicker 竞态）
- 修复后复审（`3114483`）：`approve`，无剩余 critical/major
- `beetclip.exe` 已加入 `*.exe` 忽略规则，未进入提交
- 人工 UI 冒烟（托盘/快速选择/粘贴/语言/插件）建议在合并前由用户本机确认一次

### Commits

- `62b577c` docs: design modular UI decoupling
- `37fb576` refactor: split BeetClip into appcore and UI panel packages
- `3114483` fix: synchronize lazy QuickPicker window creation
- （本 finalize 提交单独记录 spec）

Base: `762f1c7` · Head: `3114483` · Branch: `feature/beetclip-v1` · Workspace: `D:\任务\pro-beetclip`

## [S1] Problem

`beetclip/main.go` 约 1794 行，混合了应用状态、历史/收藏/设置视图、插件管理、快捷键、托盘与启动流程，阅读和维护成本较高。需要在**不改变现有功能和发布体积**的前提下，按功能拆分代码并建立清晰依赖边界。

## [S2] Design

### S2.1 目标包结构

保持单进程、单 exe；只做代码级解耦，不引入新的运行时进程或 IPC。

```text
beetclip/
  main.go                       # 组合根：启动、托盘、快捷键、主窗口、更新器
  internal/appcore/             # 应用状态、业务动作、分页、插件/语言薄封装
  internal/history/             # 历史面板、快速选择（懒创建窗口）
  internal/favorites/           # 收藏面板与收藏编辑
  internal/settings/            # 设置面板与插件设置对话框
  internal/shell/               # 主窗口框架、标签切换、对话框路由
  internal/ui/card/             # 历史/收藏共享卡片、图标、缩略图缓存
  internal/keytoast/            # 按键提示窗口
  internal/plugin/              # sidecar 二进制发现与环境变量纯工具
  internal/i18n/                # 语言候选、语言标签、目录重载纯工具
  internal/store/               # SQLite 数据库（保持现状）
  internal/search/              # 检索协议与 Router（保持现状）
  locales/                      # i18n 目录与生成的访问器（保持现状）
```

### S2.2 `internal/appcore` 契约

- 持有应用状态信号、存储依赖、分页状态和业务动作。
- 暴露给 UI 的方法保持现有行为：
  - `Refresh()`
  - `CopyToClipboard(store.Item) bool`
  - `OnItemClick(store.Item)`
  - `SaveFavorite()` / `Unfavorite(id)` / `DeleteItem(id)` / `ClearNonFav()`
  - `LoadMoreItems()` / `LoadPrevItems()` / `LoadMoreFavorites()` / `LoadPrevFavorites()`
  - 设置保存、插件设置、后端切换、快捷键录制与应用语言切换
- 不得 import UI 面板包（`history` / `favorites` / `settings` / `shell`），避免循环依赖。
- 窗口隐藏、主窗口打开等 UI 行为通过注入回调（`Update` / `HideWindow` / `OpenMain`）调用，不直接持有 `mainWin`。
- 插件管理与语言切换保留业务编排，纯发现/环境/标签逻辑委托给 `internal/plugin`、`internal/i18n`。

### S2.3 UI 面板契约

- `internal/history`：
  - 提供 `View()` 渲染历史列表。
  - 提供 `QuickPicker` 快速选择窗口；窗口在首次 `Show` 时懒创建，避免无头测试阻塞。
  - 缩略图与共享卡片通过 `internal/ui/card`。
- `internal/favorites`：
  - 提供 `View()` 和收藏编辑对话框。
- `internal/settings`：
  - 提供设置页与插件设置对话框。
- `internal/shell`：
  - 提供主窗口根视图、标签切换、标题/状态栏以及各面板路由。
- UI 包只依赖 `appcore`、`locales`、`mygo` 和工具包，不反向依赖 `main`。

### S2.4 工具包契约

- `internal/store`：继续负责 SQLite、模型、分页查询与收藏校验。
- `internal/plugin`：纯工具——二进制发现（`FindBinary`）、sidecar 环境（`Env`）、目录探测（`DirExists` / `FirstExistingDir`）。`appcore` 仍负责 `EnsureSidecar` / `ActivateBackend` / 插件设置对话框编排，复用 `internal/search` 的协议和 `Sidecar`。
- `internal/i18n`：纯工具——语言候选合并（`Tags` / `AppTags`）、目录加载入口；`locales` 继续只负责消息目录。
- `internal/keytoast`：承接按键提示窗口、尺寸、定位、透明玻璃样式和定时隐藏。
- `internal/ui/card`：历史/收藏共用的条目卡片、图标与缩略图缓存。

### S2.5 组合根

`main.go` 只保留：

- `mygo.App`、单实例、更新器、托盘和全局快捷键注册
- 创建 `appcore.App`、各 UI 面板、`keytoast` 和主窗口
- 启动/停止 watcher、sidecar、数据库
- 暴露 `showMain` 等组合回调与 `a.Update` / `a.HideWindow` / `a.OpenMain` / `a.Quick` 注入

### S2.6 测试与验收

- `go build ./...`、`go vet ./...`、`go test ./...` 全部通过。
- 现有测试迁移到对应包：
  - `main_test.go` 保留在根包，改用 `appcore.New` + 各面板
  - `keytoast_test.go` → `internal/keytoast`
  - `pagination_test.go` → `internal/appcore`
  - `winutil` 测试保持不变
- 手动回归：
  - 历史/收藏列表、分页、搜索、点击复制与自动填入
  - 快速选择浮窗与图片缩略图
  - 设置、快捷键、语言切换、插件设置与后端切换
  - 按键提示 Ctrl+C/V/Z/S
- `main.go` 目标控制在约 400–600 行，仅保留组合与生命周期代码。

## [S3] Out of Scope

- 不拆分数据库、插件为独立进程，不引入 RPC/IPC。
- 不改变现有功能、快捷键、提示文案和发布版本号。
- 不引入新的 UI 框架或替换 MyGo 响应式机制。
- 不在本次重构中新增用户可见功能。

## Tasks

- [x] T1: 创建 `internal/appcore` 并迁移应用状态与业务动作 — acceptance: `go build ./...` 通过，`appcore` 不依赖 UI 面板包 (covers: S2.2)
- [x] T2: 迁移历史面板、条目卡片与快速选择到 `internal/history` — acceptance: 历史、分页、点击复制、快速选择行为不变 (covers: S2.3)
- [x] T3: 迁移收藏面板与收藏编辑到 `internal/favorites` — acceptance: 收藏保存、取消、删除流程不变 (covers: S2.3)
- [x] T4: 迁移设置页与插件设置到 `internal/settings` — acceptance: 设置保存、快捷键、语言和插件设置不变 (covers: S2.3)
- [x] T5: 迁移主窗口框架到 `internal/shell` — acceptance: 标签切换、对话框路由和状态栏不变 (covers: S2.3)
- [x] T6: 迁移按键提示到 `internal/keytoast` — acceptance: Ctrl+C/V/Z/S 提示、玻璃样式和自动隐藏不变 (covers: S2.4)
- [x] T7: 迁移插件纯工具到 `internal/plugin` — acceptance: 插件发现、环境变量、后端切换编排行为不变 (covers: S2.4)
- [x] T8: 迁移语言纯工具到 `internal/i18n` — acceptance: 中英文切换与语言目录重载不变 (covers: S2.4)
- [x] T9: 将 `main.go` 收敛为组合根 — acceptance: 仅保留启动、托盘、快捷键、窗口与服务装配，目标行数约 400–600 (covers: S2.5)
- [x] T10: 完成构建、测试与人工回归 — acceptance: `go build ./...`、`go vet ./...`、`go test ./...` 通过；自动化与独立评审完成，本机 UI 冒烟建议用户合并前确认 (covers: S2.6)

## Journey log

- 当前工作区为 `feature/beetclip-v1`，未创建额外 worktree。
- 已确认 `internal/store`、`internal/search`、`locales` 已是独立包，主要工作集中在 `main.go` 的应用状态、视图和插件管理迁移。
- Go 不允许在外部类型别名上定义方法，因此 UI 视图必须迁入独立包，不能只在 `main` 内做 `type app = appcore.App` 拆分。
- 面板包实际路径为 `internal/{history,favorites,settings,shell}`（非 `internal/ui/*`）；共享卡片放在 `internal/ui/card`。
- 快速选择窗改为懒创建，修复无头测试中 `mygo.NewWindow` 阻塞。
- `internal/plugin`、`internal/i18n` 承接纯工具；业务编排仍在 `appcore`，避免把 UI 信号状态搬进工具包。
- 独立评审发现懒创建 QuickPicker 竞态；已用 `winMu` 修复并复审通过（`3114483`）。
- `i18n.Load` 目前是 `dynlang.Load` 的薄封装，运行时主要使用 `AppTags`。
- `appcore` 持有 `ListRows`/`ListMetrics` 等分页渲染状态，属于分页所需，不构成 UI 面板依赖。
