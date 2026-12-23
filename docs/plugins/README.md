# BeetClip 插件开发文档

本文档面向希望为 BeetClip 编写**存储 / 检索 Sidecar 插件**的开发者。

## 1. 插件模型

BeetClip 主进程不加载进程内 DLL，也不嵌入 TypeScript 运行时。插件是：

- **独立可执行文件**（Windows 上为 `.exe`）
- 通过 **stdio 上的 JSON-line RPC** 与主进程通信
- 由主进程拉起，握手后提供检索 / 索引 / 设置能力

作者可用 **Go、Rust、C#、Node（自行打包）** 等实现；对宿主而言只关心 zip 包内的 `entry` 可执行文件。

```text
┌────────────────────────┐     stdin/stdout JSON lines     ┌──────────────────┐
│ BeetClip 主进程         │ ◄────────────────────────────► │ 你的 sidecar.exe │
│ SearchRouter / 设置 UI  │                                │ Health/Search/…  │
└────────────────────────┘                                └──────────────────┘
```

## 2. RPC 协议

- **传输**：每行一个 JSON 对象（`\n` 分隔）
- **协议版本**：`ProtoVersion = 1`（宿主 `internal/search`）

请求：

```json
{"id":1,"method":"Health","params":{"proto":1,"name":"my-plugin"}}
```

响应：

```json
{"id":1,"result":{"ok":true,"version":"1.0.0","latency_ms":1}}
```

错误：

```json
{"id":1,"error":"message"}
```

### 必须实现的方法

| 方法 | 说明 |
|------|------|
| `Health` | 握手。`params.proto` 为宿主协议版本。返回 `ok`、可选 `version`、`latency_ms`、`detail` |
| `Search` | `params: {query, limit}` → `{hits:[{id,kind,text,note,created_at,is_favorite,tags?}], total}` |
| `Index` | `params: {docs:[…]}` 索引文档（存储类插件按需实现；缓存类可 no-op 成功） |
| `Delete` | `params: {ids:[…]}` 删除文档 |

### 可选：设置对话框

| 方法 | 说明 |
|------|------|
| `SettingsSchema` | 返回 `{title, fields:[{key,label,type,placeholder,secret,default}]}` |
| `GetSettings` | 返回 `{key:value}` |
| `SetSettings` | 接收 `{key:value}` 并持久化 |

配置目录由环境变量 **`BEETCLIP_CONFIG_DIR`** 提供；插件自行读写该目录下的配置文件。宿主还会设置 `BEETCLIP_SIDECAR=1`。

### Search 命中结构

```json
{
  "id": "item-id",
  "kind": "text",
  "text": "…",
  "note": "",
  "created_at": 1710000000,
  "is_favorite": false,
  "tags": ["a"]
}
```

缓存型插件（如 Redis）对 `Search` 应始终回退到本地全文语义时，可由宿主标记 `cache-only`；通用插件请实现真实检索或明确失败以便降级。

## 3. zip 插件包格式

```text
my-plugin/                 # 压缩包内可有这一层目录，也可直接平铺
  manifest.json            # 必填
  README.md                # 推荐
  my-plugin.exe            # manifest.entry 指向的文件
  …                        # 其他资源
```

### manifest.json

```json
{
  "schemaVersion": 1,
  "id": "my-plugin",
  "name": "My Plugin",
  "version": "1.0.0",
  "proto": 1,
  "kind": "search",
  "entry": "my-plugin.exe",
  "sha256": "<64位小写十六进制，entry 文件的 SHA-256>",
  "description": "Optional",
  "homepage": "https://example.com"
}
```

| 字段 | 要求 |
|------|------|
| `schemaVersion` | 必须为 `1` |
| `id` | `[a-z0-9][a-z0-9_-]*`，安装目录名与设置中启用名 |
| `name` / `version` | 非空 |
| `proto` | `≤` 宿主协议版本 |
| `kind` | 固定 `"search"` |
| `entry` | 包内相对路径，必须以 `.exe` 结尾，禁止 `..` / 绝对路径 |
| `sha256` | entry 文件哈希，64 个 hex 字符 |

### 打包示例（PowerShell）

```powershell
cd .\my-plugin
# 计算哈希
$hash = (Get-FileHash .\my-plugin.exe -Algorithm SHA256).Hash.ToLower()
# 写入 manifest.json 的 sha256 后：
Compress-Archive -Path manifest.json,README.md,my-plugin.exe -DestinationPath ..\my-plugin-1.0.0.zip -Force
```

## 4. 安全检测（导入时）

导入 zip 时宿主执行：

1. **静态结构安检（必做）**
   - manifest 合法、`kind=search`、`proto` 兼容
   - zip 路径无穿越 / 无绝对路径
   - `entry` 存在、为 `.exe`
   - `sha256` 与文件一致
   - 体积上限（entry ≤ 50 MiB，解压总量 ≤ 100 MiB）
   - PE 架构不匹配 → **警告**（不阻断）
   - 缺少 `README.md` → **警告**
2. **Windows Defender（尽力）**
   - 若本机存在 `MpCmdRun.exe`，对 entry 扫描（**仅 MpCmdRun 路径**；PowerShell 单文件扫描不保证可用）
   - 威胁 → **禁止安装**
   - 不可用 / 出错 → 记入报告，不阻断已通过的静态检查
   - **不**对接第三方杀软（360、火绒等）

**安检通过不代表插件完全可信。** 启动后仍走 RPC 握手；失败会降级本地检索。

## 5. 本地安装步骤

1. 设置 → 检索后端 → **导入插件…**
2. 选择 zip → 查看安检报告 → 确认安装
3. 插件出现在「其他插件」列表 → **启用**（走现有 sidecar 启动）
4. 卸载：设置中对已导入插件执行卸载（若为当前后端则先回退 local）

安装位置：

```text
{UserData}/plugins/search/{id}/
{UserData}/plugins/imported.json    # 导入清单
```

## 6. 本地调试

```bash
# 在插件目录
go build -o my-plugin.exe .
# 手动握手（Windows）
echo {"id":1,"method":"Health","params":{"proto":1,"name":"my-plugin"}} | .\my-plugin.exe
```

开发时也可先解压到 `{UserData}/plugins/search/{id}/` 并手工编辑 `imported.json`，或直接用宿主 `plugin.FindBinary` 能扫到的路径放置 exe（无清单时走旧发现逻辑）。

环境变量：

| 变量 | 说明 |
|------|------|
| `BEETCLIP_SIDECAR=1` | 表示由 BeetClip 拉起 |
| `BEETCLIP_CONFIG_DIR` | 插件配置目录 |

## 7. 明确不支持（本期）

- 进程内 DLL 插件
- 直接提交 `.ts` / `.js` 源码作为 entry（请自行打包为可执行入口）
- 在线市场自动更新 / 上传通道（后续迭代）

## 8. 许可与分发

第三方插件由作者自行许可与分发。BeetClip 官方不担保第三方插件安全性；导入前请自行审阅来源。
