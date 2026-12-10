---
feature: beetclip-v1
status: delivered
updated: 2026-07-12
source: feature/beetclip-v1
---

# BeetClip v1 — 剪贴板历史与收藏

## Report

**What was built** — BeetClip：MyGo 原生 UI 剪贴板工具。托盘常驻 + 全局快捷键打开主窗口；历史为单条文本或单条图片（SQLite 持久化、哈希去重、上限淘汰且收藏不淘汰）；收藏必须填备注、可选标签，取消收藏保留历史；本地 LIKE 默认检索，搜索框经 SearchRouter 可走 Meilisearch/Elasticsearch 全文 sidecar，Redis/Memcached 仅作 cache-only（Search 恒回本地 FTS）；sidecar 为独立进程 JSON-line RPC，配置 URL 经环境变量注入，失败自动降级 local-fallback。AI（OpenAI/Ollama/Anthropic）按约定不在 v1。

**Verification** — `go build ./...` PASS；`go vet ./...` PASS；`go test -count=1 ./...` PASS（store / search / main；含收藏备注必填、淘汰跳过收藏、mock sidecar E2E、Router cache-only 与死 sidecar 降级）。独立 Review 两轮：首轮 3 项 critical FAIL → 修复后 re-review **PASS**（HEAD `d392803`）。产物：`beetclip/build/beetclip.exe` + `plugins/bin/{mock,meilisearch,elasticsearch,redis,memcached}.exe`。

## [S1] Problem

用户在 Windows 上频繁复制文本或图片，需要可追溯的剪贴板历史：能按时间找回、能收藏并写备注（必要时打标签），并在历史变大后用可插拔的检索后端加快查询。参考产品形态类似 Beetroot 类剪贴板工具；本项目以 MyGo 原生 UI 实现，产品名 **BeetClip**。

## [S2] Design

### S2.1 技术栈与应用形态

- **框架**：[MyGo](https://mygo.run/zh) `v1.0.0-beta.10`，Go 模块 `github.com/beetclip/beetclip`，纯 Go、无 cgo。
- **UI**：原生 UI（`package ui`，GPU 绘制），不使用 webview。
- **日常形态**：托盘常驻 + 全局快捷键呼出历史面板；主窗口承载完整历史/收藏/设置。
- **平台**：v1 目标 Windows（当前开发环境）；代码不主动依赖 Win 专有 API 以外的行为，便于后续 macOS/Linux。
- **项目路径**：`beetclip/`（仓库子目录），git 分支 `feature/beetclip-v1`，基线 `main`。

### S2.2 剪贴板捕获

- 使用 MyGo 桌面 API `mygo.Clipboard` 读取；应用启动后轮询或监听剪贴板变化（实现时优先事件/低频轮询，避免空转）。
- **v1 内容类型（用户确认）**：
  - **文本**：纯文本 / 富文本取纯文本预览；一条历史 = 一条单文本。
  - **图片**：PNG/JPEG 等位图；一条历史 = 一条单图片（存缩略图 + 原图引用）。
  - 不记录文件列表、自定义 MIME、混合多格式一次复制的复杂载荷（v1 边界）。
- **去重与节流**：与最近一条相同内容不重复入库；短时间连续相同仅更新 `last_seen_at`。
- **忽略策略**：可配置忽略自身写入（复制历史条目回写时避免自激）；可选忽略超大文本阈值（默认建议 1 MiB，可配置）。

### S2.3 数据模型与本地存储

- 使用 MyGo 官方 **SQLite 插件**（`plugins/sqlite`）本地持久化，路径位于用户数据目录。
- 核心表（逻辑模型）：

| 表 | 说明 |
|----|------|
| `items` | 历史条目：`id`, `kind` (`text`\|`image`), `content_text`, `content_hash`, `image_path`/`thumb_path`, `byte_size`, `source_app`(可选), `created_at`, `last_seen_at`, `is_favorite` |
| `favorites` | 收藏：`item_id` PK/FK, `note`（**必填**）, `tags`（JSON 数组字符串，可空）, `favorited_at` |
| `settings` | 键值配置（历史上限、快捷键、忽略规则、检索后端选择等） |

- **普通历史**：仅 `items` 一行，即一条单文本或单图片。
- **收藏**：必须存在对应 `items` 行，且 `favorites.note` 为非空备注；条件允许时写入 `tags`（v1 数据结构预留，UI 提供标签编辑；标签服务可为简单逗号/JSON 存储，不依赖外部服务）。
- 取消收藏可保留或删除 `favorites` 行（产品行为：取消收藏删除收藏行，历史条目仍在 `items`）。
- 历史上限：默认例如 500 条，超出按 `last_seen_at`/`created_at` 淘汰**非收藏**条目；收藏条目永不被自动淘汰。

### S2.4 历史面板 UX

- 全局快捷键（默认建议 `Ctrl+Shift+V`，可在设置中修改；冲突时 Register 失败并提示）呼出面板。
- 列表展示：时间、类型图标、文本预览或图片缩略图、收藏标记。
- 交互：
  - 点击/回车 → 写入系统剪贴板并复制成功反馈（可选自动关闭面板）。
  - 收藏按钮 → 打开收藏编辑：**备注必填**，标签可选。
  - 已收藏条目可编辑备注/标签、取消收藏。
  - 删除单条、清空非收藏历史。
- 搜索框：本地 SQLite FTS/`LIKE` 作为默认查询路径（见 S2.5 切换）。

### S2.5 检索插件（Sidecar 动态二进制）

用户选择：**动态插件二进制 = Sidecar 进程 + RPC**。

```
┌─────────────────────────────────────────────┐
│ BeetClip 主进程 (MyGo native)                │
│  capture → store(SQLite) → SearchRouter     │
│              │                              │
│              ▼                              │
│     SearchBackend interface                 │
│       Index / Delete / Search / Health      │
└──────────────┬──────────────────────────────┘
               │ 本机 RPC（HTTP 或 Unix/TCP + 长度前缀 JSON）
     ┌─────────┼──────────┬──────────┐
     ▼         ▼          ▼          ▼
 meili      elastic     redis     memcached
 sidecar    sidecar     sidecar   sidecar
```

- **发现**：应用数据目录或安装目录下 `plugins/`（如 `plugins/search/meilisearch.exe`）；主进程枚举可执行文件，启动握手（`{"proto":1,"name":"meilisearch"}`）。
- **协议**（v1 最小集）：
  - `Health() -> {ok, version, latency_ms}`
  - `Index(batch: ItemDoc[]) -> {indexed}`
  - `Delete(ids: string[]) -> {deleted}`
  - `Search(query, limit, filters) -> {hits: ItemHit[], total}`
- **文档模型** `ItemDoc`：`id, kind, text, note, tags, created_at, is_favorite, thumb_available`（图片以占位/OCR 可选字段扩展，v1 图片可仅索引元数据与备注）。
- **后端语义**：
  - **Meilisearch / Elasticsearch**：全文检索主路径；由 sidecar 负责建 index、同步。
  - **Redis**：作快速查询/缓存后端（exact/prefix 或模块可用时的搜索）；缓存热点查询结果与最近 N 条。
  - **Memcached**：仅作查询结果缓存（KV），**不承担**全文索引；主数据仍在 SQLite。
- **路由**：设置中选择「默认本地 FTS」或某一已启用 sidecar；sidecar 崩溃 → 自动回退本地 FTS 并标记降级。
- **同步**：items 增删改时，若外部后端启用，异步投递 Index/Delete；失败重试有限次后写入本地 outbox。
- 插件与主应用 **同仓不同目录**：`beetclip/plugins/search/<name>/`，独立 `main`，`go build` 产出可执行文件；v1 可先实现协议 + mock/一种真实后端，其余按同一接口补齐。

### S2.6 设置页

- 全局快捷键、历史上限、图片存储目录、忽略规则。
- 检索后端：启用/禁用 sidecar、连接地址（如 Meilisearch host、ES URL、Redis addr、Memcached addr）、测试连接、默认后端。
- **AI**：v1 不实现；仅在文档 Out of Scope 记录后续方向（见 S3）。

### S2.7 托盘与生命周期

- `mygo.NewTray`：打开面板、打开主窗口、暂停捕获、退出。
- 单实例行为 v1 可不强制；若实现则后续增强。
- 退出时 flush SQLite 与 sidecar 子进程优雅退出。

### S2.8 错误行为

- 剪贴板读取失败：记日志，跳过本次，不打断轮询。
- SQLite 失败：界面提示错误，不崩溃。
- sidecar 启动/RPC 失败：回退本地检索，设置页显示离线。
- 全局快捷键占用：设置页明确报错，不静默失败。

## [S3] Out of Scope

- **自定义 AI（OpenAI / Ollama / Anthropic）**：v1 不实现。后期方向（用户确认）：AI 整理剪贴历史、清理不常用记录、从历史中提取有用数据等——另开 feature。
- OCR 图片全文检索（可列为后续）。
- 多格式/文件列表/自定义 MIME 全量捕获。
- 云同步、多设备、端到端加密。
- 移动端（iOS/Android）与浏览器版。
- 动态加载 `.so/.dll`（Go `plugin` 包）——明确不采用。

## Tasks

- [x] T1: 初始化 MyGo 原生工程骨架与基础窗口/托盘 — acceptance: `go test ./...` 通过，应用可启动并显示占位历史 UI (covers: S2.1)
- [x] T2: SQLite 存储层与 items/favorites/settings 模型 — acceptance: 单测覆盖增删改查、收藏 note 必填校验、上限淘汰跳过收藏 (covers: S2.3)
- [x] T3: 剪贴板捕获与去重写入 — acceptance: 复制文本/图片后历史出现对应单条记录；重复复制不刷屏 (covers: S2.2)
- [x] T4: 历史面板列表、搜索（本地默认）、点击复制 — acceptance: 快捷键呼出面板，可搜索并点击回填剪贴板 (covers: S2.4)
- [x] T5: 收藏流程（备注必填 + 标签可选）与取消收藏 — acceptance: 无备注不能保存收藏；标签可写入并回显；取消后历史仍在 (covers: S2.3, S2.4)
- [x] T6: 检索 Sidecar 协议、进程管理与 SearchRouter 回退 — acceptance: mock sidecar 可 Index/Search；杀掉 sidecar 后自动回退本地 FTS (covers: S2.5)
- [x] T7: 至少一种真实检索后端 sidecar（优先 Meilisearch）+ 设置页连接配置 — acceptance: 配置地址后测试连接成功，搜索走外部后端 (covers: S2.5, S2.6)
- [x] T8: Redis / Memcached sidecar（缓存语义）与统一设置 UI — acceptance: 设置可切换后端；Memcached 仅缓存不冒充全文 (covers: S2.5, S2.6)
- [x] T9: 托盘菜单、全局快捷键注册与错误提示 — acceptance: 托盘可开面板/退出；快捷键冲突时 UI 可见错误 (covers: S2.7, S2.8)
- [x] T10: 集成验证与打包 — acceptance: `go test ./...` 与关键手工路径通过记录 (depends: T1–T9)

## Journey log

- 首轮独立 Review FAIL（3 critical）：UI 检索未走 Router、sidecar 未注入设置 URL、Memcached/Redis 伪全文。修复后 re-review PASS（`d392803`）。
- 教训：cache-only 后端必须在 Router 层短路 Search，不能只靠插件文档约定。
- 已知次要项（不阻塞交付）：`refresh()` 可能用 `ActiveName()` 覆盖 degraded 标签；cache-only 死进程不一定 dropActive；本地检索为 SQLite LIKE（spec 允许）。
