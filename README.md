# BeetClip

> 感谢 **Beetroot**——优秀的剪贴板历史工具，给了我们很多产品与交互上的启发。BeetClip 是站在它肩膀上、面向可插拔检索与自定义扩展的另一条实现路径。

**BeetClip** 是一款用 [MyGo](https://mygo.run/)（Go 原生 UI）实现的桌面剪贴板历史工具：托盘常驻、全局快捷键呼出、文本/图片历史、带备注与标签的收藏，以及可切换的检索后端插件（Sidecar 进程）。

- **平台**：Windows（主要开发与验证环境）；MyGo 理论上也支持 macOS / Linux  
- **语言 / 框架**：Go + MyGo 原生 UI（无 cgo、无 Electron）  
- **许可证**：[MIT](LICENSE) — 使用、修改、分发时须**保留**文件中的版权声明与许可文本（署名）  

---

## 反馈渠道

- **Telegram 群**：[https://t.me/+jpvzyMt3XQxjYWQ1](https://t.me/+jpvzyMt3XQxjYWQ1)

---

## 为什么是 BeetClip（与 Beetroot 的不同）

| 维度 | Beetroot（参考） | BeetClip |
|------|------------------|----------|
| 定位 | 成熟的剪贴板历史体验 | 同类能力 + **可插拔检索架构** |
| 存储与查询 | 内置本地检索 | **本地默认**，并可切换 **Meilisearch / Elasticsearch** 等 sidecar |
| 扩展方式 | 产品内置能力 | **每个插件独立进程 + 自己的设置弹框**（schema 由插件声明） |
| 缓存型后端 | — | **Redis / Memcached** 仅作缓存，全文仍走本地（不冒充全文检索） |
| AI | — | 规划中（整理历史、清理不常用条目等），**v1.0 不含** |
| 实现栈 | 各平台原生/既有栈 | **MyGo + 纯 Go**，单二进制友好 |

相同点：都把「历史可找回、可收藏」作为核心；都强调轻量常驻。不同点在于 BeetClip 把**检索后端做成了可替换的插件协议**，方便以后接企业内已有的搜索/缓存设施。

---

## 功能一览

- **剪贴板历史**：单条 **文本** 或 **图片**；内容哈希去重；可配置上限，淘汰时**跳过收藏**
- **收藏**：必须填写 **备注**，可选 **标签**；取消收藏后历史仍保留
- **全局快捷键**：默认 `Ctrl+Shift+V`；设置页用 **快捷键录制控件** 改键（需含 Ctrl/Alt/Super 或 F 键）
- **多语言（i18n）**：JSON 消息目录 `locales/*.json`，提供 **简体中文 / English**；设置 → 通用 → **界面语言** 切换；支持 **运行时热加载** 语言文件
- **关闭按钮行为**（设置 → 通用）：**询问** / **最小化到托盘** / **退出程序** 三选一
- **托盘**：**双击**打开主窗口；单击/右击出菜单；可暂停/恢复捕获；图标与任务栏一致
- **检索**  
  - 默认：本地 SQLite（LIKE）  
  - 插件：`meilisearch`（全文）、`redis`（缓存）；本地 FTS 为默认
  - 失败自动 **降级本地**，状态栏可见  
  - 设置页 **默认只显示当前启用的插件**，其余收在「其他插件 / 切换…」折叠区  
- **插件设置**：每个插件自己的配置弹框与配置文件（见下文）
- **Redis 常用配置**：地址、用户名、密码、库号、TLS、超时、键前缀、缓存 TTL、重试等

---

## 更新记录

完整版本历史见 **[CHANGELOG.md](CHANGELOG.md)**。

### v1.4.2

- **主题**：粉红 / 翠绿 / 靛蓝 / **满天星紫（默认）**；顶栏 2×5 色点  
- **收藏搜索**：独立搜索框，不再被历史关键词过滤  
- **收藏编辑**：卡片可改备注/标签  
- **代码清理**：移除未使用代码  

### v1.4.1

- **主题扩展**：初春 / 青花瓷 / 藕荷 / 金黄（浅色+深色，跟随系统）；顶栏 2×3 色点  
- **历史图片**：恢复列表缩略图  
- **主题持久化**：重启后记住上次主题  

### v1.4.0

- **切换 Tab 闪退修复**：反复切页/连点标签不再崩溃（MyGo beta.15 + 面板横排布局）  
- **关闭=退出程序**：点关闭后真正退出并移除托盘图标  
- **插件 Tab**：独立「插件」页管理后端与导入  
- **设置页**：通用设置与插件管理分离  
- **顶栏名言**：随机诗句标题 + 可调刷新间隔（默认 5 分钟）  
- **主题**：顶栏色点切换默认 / 新年红（跟随系统深浅色）  
- **语言热加载**：可发现新增的 `locales/*.json`  
- **按键提示**：文字颜色跟随系统深/浅色  

### v1.3.3-plug

- **插件中心（本地）**：设置 → 检索后端支持 **导入 zip 插件包**、安检报告确认、卸载；**开发文档**入口
- **安全检测**：manifest / 路径 / SHA-256 静态检查 + Windows Defender（MpCmdRun）尽力扫描
- **代码级解耦**：`appcore` 与历史 / 收藏 / 设置 / shell 面板分包，`main.go` 收敛为组合根

### v1.1.0

- 关闭按钮行为可配置：询问 / 托盘 / 退出  
- 插件列表默认只显示当前启用项，其余折叠  
- i18n：中英 JSON + 运行时重新加载语言文件  
- Redis：ACL 用户/密码/库号及 TLS、超时、缓存等常用项  
- 修复：首页/设置滚动到底、Sqlitecore 缺失导致无法启动  
- 构建：`build.ps1`（`mygo build` + strip），托盘图标与任务栏统一  
- 托盘双击打开主窗口  

### v1.0.0

- 首个正式版：历史 / 收藏 / 托盘快捷键 / Sidecar 检索插件 / MIT 许可证  

---

## 热更新（GitHub Release 标签）

基于 **GitHub Tags / Releases**（如 `v1.2.0`）的 **签名校验热更新**（MyGo Updater）：

1. **密钥**（已执行 `mygo keygen`，私钥勿提交仓库）  
   - 公钥：`beetclip/mygo.json` → `updates.publicKey`  
   - 私钥：默认 `%AppData%\mygo\update-keys\mygo-update.key`（或 `MYGO_UPDATER_PRIVATE_KEY`）  
2. **检查方式**：**仅手动**（已关闭后台自动检查）  
   - 托盘菜单 → **检查更新**  
   - 设置 → 通用 → **检查更新**  
   - 弹出官方更新窗口：安装 / 稍后 / 跳过该版本  
3. **发布新版本**：  
   - 更新 `CHANGELOG.md` 中该版本章节（`## 1.2.0`）  
   - 提升 `mygo.json` 的 `version`  
   - `.\build.ps1`（自动读私钥）→ 打 tag `v1.2.0` → `mygo build` 产物与 `update-windows-amd64.json` 上传 GitHub Release（正式版，非预发布）  
4. 已安装应用通过 `updates.github: SFFI/beetclip` 读取最新正式 Release 清单并校验签名。

开发构建（`mygo dev`）无法自我更新，手动检查会提示原因。

---

## 多语言（i18n）

消息目录在 `beetclip/locales/`，**JSON 配置**：

| 文件 | 语言 |
|------|------|
| `zh-Hans.json` | 简体中文（源语言，`mygo.json` → `i18n.source`） |
| `en.json` | English |

- 配置：`mygo.json` → `"i18n": { "dir": "locales", "source": "zh-Hans" }`
- 生成代码：`go tool mygo generate` → `locales/catalog_gen.go`（类型安全的 `locales.Xxx()`）
- **切换**：设置 → 通用 → **界面语言**（调用 `mygo.App.SetLocale`，会持久化）
- **动态加载**：启动时优先读取 exe 旁的 `locales/*.json`（或用户数据目录 `locales/`）；改 JSON 后点 **「重新加载语言文件」** 即可生效，**无需重新编译**。构建脚本会把 JSON 拷到产物目录。
- 校验：`go tool mygo i18n check`
- 新增语言：把 `ja.json` 放进 `locales/`（键与源语言一致）→ 可选 `go tool mygo generate` 更新内嵌默认 → 运行时点重新加载即可出现在语言按钮中

---

## 目录结构

```text
.
├── beetclip/                 # 应用与插件源码
│   ├── main.go               # UI、托盘、快捷键、插件设置弹框
│   ├── internal/
│   │   ├── store/            # SQLite 历史 / 收藏
│   │   ├── capture/          # 剪贴板监听
│   │   └── search/           # SearchRouter、Sidecar RPC
│   ├── plugins/search/
│   │   ├── settings/         # 插件配置读写（共享库）
│   │   ├── meilisearch/
│   │   ├── elasticsearch/
│   │   ├── redis/
│   │   ├── memcached/
│   │   └── mock/
│   └── mygo.json
├── docs/compose/spec/        # 功能规格（Compose Next）
└── README.md
```

---

## 环境要求

- **Go 1.27.3+**（`go.mod` 会按需切换 toolchain）  
- 构建 MyGo 工具：模块内已通过 `tool github.com/egoist/mygo/cmd/mygo` 引用  
- Windows 下日常运行 **不需要** 安装 Meilisearch 等外部服务；只有启用对应插件时才需要  

---

## 编译

**必须用 MyGo 打包**，否则缺少 `Sqlitecore` 原生模块，启动会报  
`Sqlitecore has no build for windows-amd64`：

```powershell
cd beetclip
.\build.ps1          # mygo build + 全部 sidecar，产物在 build\windows-amd64\
.\build.ps1 -Clean
```

产物：
- `build\windows-amd64\BeetClip.exe`（约 12MB，已含 SQLite 原生库）
- `build\windows-amd64\plugins\bin\*.exe`
- `build\beetclip.exe`（同主程序的副本，方便旧路径）

手动等价：

```powershell
cd beetclip
go tool mygo build -skip-installer
# 插件仍可用 strip 编译：
$ld = "-H=windowsgui -s -w"
foreach ($p in @("meilisearch","redis")) {
  go build -trimpath "-ldflags=$ld" -o "plugins\bin\$p.exe" "./plugins/search/$p"
}
```

说明：
- **不要**只用 `go build` 编主程序——不会带上 MyGo 的原生 SQLite 模块  
- 插件 sidecar 无原生依赖，可用 `-s -w` 减体积  
- 测试：`go test ./...`

---

## 运行

```powershell
.\build\beetclip.exe
```

1. 看任务栏托盘区（或 `^` 溢出区）中的 BeetClip 图标  
2. **双击**图标或按 `Ctrl+Shift+V` 打开主窗口  
3. 复制一段文本，在「历史」中确认已记录  

**单实例**：再次启动只会唤起已运行窗口。  

**开机自启**：设置 → 通用 → **开机自启动**（当前用户登录项；任务管理器「启动」可再关闭）。  
**关闭按钮**：设置里点选「询问 / 托盘 / 退出」后**立即保存**，无需再点保存按钮。

### config.yaml

程序启动时读取 **exe 同目录** 或 **用户数据目录** 下的 `config.yaml`（模板见 `beetclip/config.yaml`）：

```yaml
open_at_login: false
close_action: ask   # ask | tray | quit
hotkey: "Ctrl+Shift+V"
history_limit: 500
search_backend: local
```

文件中的值会写入内置设置；之后在 UI 里修改并保存会覆盖数据库。

**快捷键**：设置里点击录制框后按下组合键（含 **Ctrl+`** 等；需 Ctrl/Alt/Super 或 F1–F12）。  
说明：MyGo `ShortcutRecorder` 不识别反引号， BeetClip 已改为自定义录制以支持 `Ctrl+\``。

### SmartScreen（未签名应用）

他人电脑上可能提示「Microsoft Defender SmartScreen 阻止了无法识别的应用启动」。  
这是 Windows 对**无代码签名**程序的机制，**应用代码无法彻底消除**。可选：

1. 提示时点 **「更多信息」→「仍要运行」**  
2. 对外分发：购买 **OV/EV 代码签名证书** 对 exe 签名  

开发热重载：

```powershell
cd beetclip
go tool mygo dev
```

---

## 启用检索插件

### 1. 准备二进制

将 sidecar 放到主程序能发现的目录之一（按查找顺序）：

- `<用户数据>\plugins\bin\`  
- 与 `beetclip.exe` 同级的 `plugins\bin\`  
- `<用户数据>\plugins\search\`  

编译产物默认在 `beetclip\plugins\bin\`，复制到 `build\plugins\bin\` 即可随主程序分发。

### 2. 在设置中启用

打开 **设置 → 检索后端**：

- **默认只显示当前启用的插件**（含「已启动」徽章与「设置…」）  
- 点 **「其他插件 / 切换…」** 展开全部后端，再点 **启用** 即切换；切换后折叠区自动收起  
- 已是当前后端时再点启用会提示 **「已在运行」**，避免重复拉起进程  

### 3. 插件自己的设置弹框

连接参数**不在**主设置页填写，而在各插件的 **「设置…」** 弹框中（字段由插件通过 RPC 声明）：

| 插件 | 配置项（示例） | 配置文件 |
|------|----------------|----------|
| meilisearch | 服务地址、API Key | `<用户数据>\plugin-config\meilisearch.json` |
| elasticsearch | 服务地址、API Key | `…\elasticsearch.json` |
| redis | 地址、用户名、密码、库号、TLS、超时、键前缀、缓存 TTL、重试 | `…\redis.json` |
| memcached | 地址 | `…\memcached.json` |
| mock | 备注（测试用） | `…\mock.json` |

保存后若该插件正在使用，会**自动重启** sidecar 以加载新配置。

### 4. 外部服务示例（可选）

**Meilisearch：**

```powershell
# 例：Docker
docker run -d -p 7700:7700 --name meili getmeili/meilisearch:v1.11
# 若开启鉴权，在插件设置里填 Master Key
```

**Elasticsearch / Redis / Memcached** 同理：本机或局域网起好服务后，在插件设置里填地址即可。

### 5. 协议说明（给插件作者）

主进程 ↔ sidecar 使用 **stdio JSON-Line RPC**：

- `Health` / `Index` / `Delete` / `Search`  
- `SettingsSchema` / `GetSettings` / `SetSettings`  

环境变量 `BEETCLIP_CONFIG_DIR` 指向插件配置目录；**配置读写由插件完成**，主程序只负责按 schema 渲染表单。

`redis` / `memcached` 为 **cache-only**：`Search` 会被拒绝并回退本地全文，避免假装成搜索引擎。

---

## 默认快捷键与托盘

| 操作 | 行为 |
|------|------|
| `Ctrl+Shift+V` | 打开主窗口 |
| 托盘双击 | 打开主窗口 |
| 托盘单击 / 右击 | 弹出菜单 |
| 窗口关闭按钮 | 由设置决定：**询问** / **最小化到托盘** / **退出程序** |

---

## 路线图（非承诺）

- [ ] AI 整理历史（总结、清理低频、提取信息）— OpenAI / Ollama / Anthropic  
- [ ] 图片 OCR 进入全文索引  
- [ ] 外部索引同步 outbox / 重试  
- [ ] 密钥进系统凭据库  
- [ ] 更完整的安装包与自动更新  

---

## 致谢

- **[Beetroot]** — 剪贴板历史产品的标杆参考，本项目在思路上深受启发，特此致谢。  
- **[MyGo](https://mygo.run/)** — 提供原生 UI、托盘、全局快捷键、SQLite 等桌面能力。  
- **Meilisearch / Elasticsearch / Redis / Memcached** 社区 — 检索与缓存生态。  

---

## 许可证

本项目采用 **MIT License**，全文见 [LICENSE](LICENSE)。

**署名要求（必须保留）：** 任何副本或实质性部分都必须保留  
`Copyright (c) 2026 BeetClip contributors`  
以及完整的 MIT 许可声明（见 LICENSE 文件）。再分发、闭源集成或商用时同样适用。

第三方组件（如 MyGo、Meilisearch 客户端逻辑所依赖的生态等）请遵循其各自许可证。
