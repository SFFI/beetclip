---
feature: plugin-center
status: delivered
updated: 2026-12-22
source: feature/plugin-center
---

# 插件中心（本地导入 + 安检 + 开发文档）

## Report

**What was built** — 在保持 Sidecar 单进程模型的前提下，为 BeetClip 增加本地插件中心第一期：`docs/plugins/README.md` 开发文档；zip 包（manifest + exe）本地导入；静态结构安检（路径/哈希/协议/保留 ID）+ Windows Defender（MpCmdRun）尽力扫描；`imported.json` 清单与 `FindBinary` 兼容；设置页「导入插件…」「开发文档」、安检报告确认框与导入插件卸载（active 后端先回退 local）。安装为 stage-then-swap，避免失败 reinstall 破坏旧目录。在线市场/上传/DLL/进程内 TS 明确不在本期。

**Verification** — `go build ./...` PASS；`go vet ./...` PASS；`go test -count=1 -timeout 120s ./...` PASS；`go tool mygo i18n check` 128 messages。独立评审首轮 `request-changes`（原子安装、导入竞态、zip 写入限额、保留 ID 等）→ 修复后复审 **approve**（HEAD `af878af`）。Base `311dd33` · Head `af878af` · workspace `.worktrees/plugin-center`。本机 GUI 导入全流程建议合并前人工点验一次。

## [S1] Problem

BeetClip 已支持可插拔检索 Sidecar（Meilisearch、Redis 等），但第三方作者与用户缺少：

1. 清晰的**插件开发文档**与包规范；
2. **本地导入**第三方 zip 插件包的路径（安装/卸载）；
3. 导入时的**安全检测**，降低随意执行来路不明二进制的风险。

在线市场浏览与动态上传通道本期不做（见 Out of Scope），先打通「规范 + 本地导入 + 安检」，为后续社区生态铺路。

## [S2] Design

### S2.1 范围与分期

- **插件类型（本期）**：仅**存储/检索 Sidecar 插件**（与现有 `internal/search` 协议一致）。
- **运行时模型（已确认）**：**仅 Sidecar（独立进程 + stdio JSON-line RPC）**。
  - **明确排除**进程内 DLL（与纯 Go/无 cgo 冲突，Windows 支持差，崩溃半径大）。
  - **明确排除**本期嵌入 TypeScript/JS 运行时。
  - 作者可用 TS/其他语言编写，但须自行编译或以 Node 等方式**打包成 zip 内的 sidecar 入口**（`manifest.entry`）；宿主只识别可拉起的入口文件，不识别 `.ts` 源码。
- **本期交付**：
  1. 插件开发文档（仓库内 Markdown + 应用内可打开入口）；
  2. zip 插件包本地导入、安装到用户插件目录、卸载；
  3. 导入时静态结构安检 + 尽力调用 Windows Defender 扫描。
- **后续分期**：在线目录浏览、动态上传/审核通道（不在本文档实现）。

### S2.2 插件包格式（zip）

插件分发单位为 **zip**，解压后布局：

```text
my-plugin/
  manifest.json          # 必填
  README.md              # 推荐
  my-plugin.exe          # Windows sidecar 可执行（或 manifest 声明的入口）
  ...                    # 可选资源
```

`manifest.json` 最小字段：

| 字段 | 类型 | 说明 |
|------|------|------|
| `schemaVersion` | int | 当前为 `1` |
| `id` | string | 稳定 ID，`[a-z0-9][a-z0-9_-]*`，与设置中插件名一致 |
| `name` | string | 展示名 |
| `version` | string | semver 风格，如 `1.0.0` |
| `proto` | int | Sidecar 协议版本，须等于或低于宿主 `search.ProtoVersion`（当前 1） |
| `kind` | string | 固定 `"search"` |
| `entry` | string | 相对路径的可执行文件（如 `my-plugin.exe`） |
| `sha256` | string | **entry 文件**的十六进制 SHA-256 |
| `description` | string | 可选简介 |
| `homepage` | string | 可选主页 URL |
| `minAppVersion` | string | 可选，最低 BeetClip 版本 |

约束：

- zip 内路径必须是相对路径，禁止 `..`、绝对路径、盘符、符号链接逃逸。
- `entry` 必须落在包根目录一层或明确子目录内，且指向已声明文件。
- 导入目标：`{UserDataDir}/plugins/search/{id}/`（每插件一目录），二进制可被现有 `plugin.FindBinary` 发现（见 S2.4）。

### S2.3 本地导入流程与 UI

入口：**设置 → 检索/插件区**（现有插件列表附近）增加：

- **「导入插件…」**：选择 `.zip` → 解压到临时目录 → 安检 → 确认对话框展示报告 → 安装。
- **「开发文档」**：打开仓库内文档（优先打开用户数据目录旁/内置路径的 `docs/plugins/README.md`；找不到则打开 GitHub 文档 URL 或复制路径提示）。
- 已安装第三方插件行：显示 `id@version`、来源（imported）、**卸载**按钮（不卸载内置的 `meilisearch`/`redis` 源码构建产物除非用户显式确认且其来自导入目录）。

确认对话框必须展示：

- 安检结论：`pass` / `warn` / `fail`（fail 则禁止安装）；
- 静态检查明细；
- Defender 扫描结果（若可用）：clean / threat / unavailable / error。

用户取消则删除临时解压目录，不写入插件目录。

### S2.4 安全检测（静态 + Defender 尽力）

**A. 静态结构安检（必做，同步）**

| 检查 | fail 条件 |
|------|-----------|
| zip 可读、非空 | 无法打开 |
| 含合法 `manifest.json` | 缺失/JSON 非法/字段不全 |
| `id`/`kind`/`proto`/`entry` 合法 | 格式或 kind 不匹配 |
| `proto` ≤ 宿主协议 | 超过 `search.ProtoVersion` |
| 路径安全 | 绝对路径、`..`、盘符、可疑链接 |
| `entry` 存在且为普通文件 | 缺失或为目录 |
| `entry` 扩展名 | 非 `.exe`（Windows）→ fail；其他平台可后续扩展 |
| `sha256` 匹配 | 与 entry 实际哈希不一致 |
| 可选：PE机器架构 | 与当前 GOARCH 明显不符 → **warn**（不 fail，便于交叉提示） |
| 单文件/包体大小上限 | 超过上限（建议 50 MiB entry、100 MiB zip）→ fail |

静态结果结构（逻辑）：

```text
ScanReport{
  level: pass|warn|fail
  checks: [{id, level, message, detail?}]
  defender?: {status: clean|threat|unavailable|error, detail?}
}
```

任一 `fail` → 无法安装。存在 `warn` → 可安装，但 UI 必须高亮。

**B. Windows Defender 尽力扫描（异步可选）**

- 仅当系统存在 Defender 命令（`MpCmdRun.exe` 或可用 PowerShell Defender 模块）时尝试。
- 对**临时解压目录中的 entry**发起快速扫描；超时（建议 30s）或命令失败 → `unavailable`/`error`，**不阻断**静态已通过的安装（用户可在报告中看到）。
- 检测到威胁（`threat`）→ 视为 **fail**，禁止安装并提示隔离建议。
- **不**尝试对接 360/火绒等第三方杀软（无稳定公共 API）。
- 扫描失败不得崩溃主进程；错误写入报告与日志。

**C. 安装后边界**

- 安检通过 ≠ 完全可信；启动 sidecar 仍走现有 `search.StartSidecar` 握手与降级逻辑。
- 不在导入阶段自动 `ActivateBackend`；用户在现有设置里启用。
- 卸载：若该插件为当前 active backend，先回退 `local`，再删目录。

### S2.5 与现有发现机制的兼容

现有 `plugin.FindBinary` 候选包含 `{dir}/{name}.exe` 与 `{dir}/plugins/bin/...` 等。导入布局为：

```text
{UserDataDir}/plugins/search/{id}/{entry.exe}
```

需扩展发现逻辑（或导入时额外放置/记录路径）：

1. **优先**：维护 `imported plugins` 清单（如 `{UserDataDir}/plugins/imported.json`：`[{id, version, path, sha256, installedAt}]`），`FindBinary`/设置列表优先读清单；
2. 兜底：扫描 `{UserDataDir}/plugins/search/*/` 下与 manifest 一致的 exe。

设置页「其他插件」列表合并：内置硬编码名（meilisearch/redis）+ 清单中导入插件。

### S2.6 开发文档

仓库路径：`docs/plugins/README.md`（中文主文档），可含：

- 插件是什么、与主进程边界（stdio JSON-line RPC、`ProtoVersion`、Health/Search/SettingsSchema/GetSettings/SetSettings）；
- zip 打包规范与 `manifest.json` 字段表；
- 安检规则说明与常见失败原因；
- 最小示例（可引用 `plugins/search/redis` 或 mock 结构）；
- 调试：环境变量 `BEETCLIP_SIDECAR=1`、`BEETCLIP_CONFIG_DIR`、如何本地 `go build` 后 zip 导入。

应用内「开发文档」入口按 S2.3 打开；不强制把全文塞进 UI。

### S2.7 代码边界（在模块化分包之上）

```text
internal/plugin/           # 扩展：manifest、zip 解包、安检、imported 清单、FindBinary 兼容
internal/plugin/scan_*.go  # 静态安检 + Defender 尽力调用
internal/settings/         # 导入/卸载/文档入口 UI
internal/appcore/          # 导入状态、进度/报告信号、调用 plugin 包
docs/plugins/README.md     # 开发文档
```

- `appcore` 不直接解析 zip 细节，委托 `plugin` 包。
- 不引入新进程、不引入在线市场客户端。
- 复用现有 i18n（`locales/*.json` 新增文案键）。

### S2.8 测试与验收

- 单测（`internal/plugin`）：
  - manifest 解析与非法样例；
  - 路径穿越 / 绝对路径 zip 拒绝；
  - sha256 不匹配 fail；
  - 合法最小 zip → pass（可用测试内生成）；
  - imported 清单读写与 FindBinary 命中导入路径。
- `go build ./...`、`go vet ./...`、`go test ./...` 通过。
- 手动：导入合法包出现在设置并可启用；篡改哈希包被拒；卸载后列表消失；文档入口可打开。

## [S3] Out of Scope

- 在线插件市场浏览、搜索、评分、自动更新。
- 动态上传通道、账号、服务端审核流水线。
- 非检索类插件（导出、AI、捕获过滤等）。
- 进程内 DLL 插件、进程内 TypeScript/JS 插件引擎。
- 对接第三方杀软（360、火绒等）的扫描 API。
- 插件沙箱/容器化强制隔离（仅进程级 sidecar 边界）。
- macOS/Linux 专用安装包格式（预留扩展，本期以 Windows `.exe` 为准）。

## Tasks

- [x] T1: 编写 `docs/plugins/README.md` 开发文档（协议、manifest、打包、安检说明） — acceptance: 文档覆盖 RPC 方法、zip 布局、manifest 字段与导入步骤 (covers: S2.6)
- [x] T2: 实现 manifest 解析与 zip 安全解包 + 静态结构安检 — acceptance: 单测覆盖路径穿越、哈希、非法 manifest；合法包 pass (covers: S2.2, S2.4A)
- [x] T3: 实现 imported 清单与 `FindBinary`/设置列表兼容导入插件 — acceptance: 导入后设置页可见且可走现有激活路径 (covers: S2.5)
- [x] T4: 实现 Defender 尽力扫描并写入 ScanReport — acceptance: 不可用时不阻断；threat 时 fail；单测可用 fake 命令 (covers: S2.4B)
- [x] T5: 设置页「导入插件…」「开发文档」与卸载、安检报告 UI — acceptance: 导入→确认→安装/取消全流程；卸载回退 local (covers: S2.3)
- [x] T6: i18n 文案与全量 build/vet/test + 手动回归 — acceptance: 中英文案齐全；三条命令通过；自动验证与独立评审完成，本机 GUI 点验建议合并前确认 (covers: S2.8)

## Journey log

- 已确认：本期仅存储/检索插件；先本地导入，在线市场与上传后续；安检=静态+Defender 尽力；包格式 zip；UI 在设置→插件区；worktree `.worktrees/plugin-center`，基线 `feature/beetclip-v1`@`311dd33`。
- 第三方杀软无稳定公共 API，产品上不承诺对接。
- 运行时模型确认为**仅 Sidecar**：排除进程内 DLL 与本期 TS 引擎；TS 作者通过自行打包 sidecar 入口接入。
- 独立评审 critical：Install 不可先删旧目录 → 改为 stage-then-swap + 哈希校验；导入单飞；zip 按实际写入字节限额；拒绝 `local`/`meilisearch`/`redis` 保留 ID。复审 approve @ `af878af`。
- Defender 实际依赖 `MpCmdRun.exe`；PowerShell 单文件扫描路径标记 unavailable 并已写入文档。
