# Changelog

## 1.4.2

### Features
- **主题扩展**：新增「粉红 / 翠绿 / 靛蓝 / 满天星紫」四套主题；**默认主题为满天星紫**（无偏好时）；顶栏 2×5 色点
- **收藏搜索**：收藏页独立搜索框；历史搜索词不再过滤收藏列表
- **收藏编辑**：收藏卡片新增编辑按钮，可修改备注与标签

### Changes
- **代码清理**：移除未使用信号/函数/文案，统一 gofmt

## 1.4.1

### Features
- **主题扩展**：新增「初春 / 青花瓷 / 藕荷 / 金黄」四套主题（各含浅色与深色，跟随系统外观）；顶栏 2×3 色点切换，悬停显示名称
- **历史图片**：恢复历史/收藏列表中图片条目的缩略图展示

### Fixes
- **主题持久化**：重启后恢复上次选择的主题（启动时在 UI 线程重新应用 `ui_theme`）

## 1.4.0

### Fixes
- **切换 Tab 闪退**：修复反复切换/连点标签页时的空指针崩溃（`TabPanels` 销毁旧页时 `ui.Row` 清理异常）；面板内横排改用 `Column + Direction(Horizontal)`，回归连点 20 轮通过
- **关闭按钮=退出程序**：点击关闭后立即 `Quit` 并清理托盘图标，不再残留托盘
- **MyGo**：升级至 `v1.0.0-beta.15`

### Features
- **插件 Tab**：主窗口新增「插件」页，集中管理检索后端、启用/重启/设置、导入插件与开发文档
- **设置页调整**：通用设置与插件管理分离，设置页更精简
- **顶栏名言**：标题改为 `locales/data/poems.json` 中中/英文诗句随机一句；悬停仍显示 BeetClip

### Improvements
- **主题**：顶栏色点切换「默认 / 新年红」；新年红含浅色与深色，跟随系统外观；悬停显示名称 Tooltip
- **名言刷新间隔**：设置 →「名言刷新（分钟）」可调，默认 5 分钟自动换一句
- **语言热加载**：扫描全部候选语言目录，新增 `de.json` 等文件点「重新加载语言文件」后可出现
- **按键提示**：文字颜色跟随系统深/浅色（浅色模式深字、深色模式浅字）
- **收藏列表**：卡片间距与历史一致，略微拉开
- **插件中心（承接 1.3.3-plug）**：zip 本地导入、静态安检 + Defender 尽力扫描、开发文档

### Notes
- 标签页「插件」的选中状态可在重启后恢复（`ui_tab=3`）
- 诗句数据在 `locales/data/poems.json`（不参与 ARB i18n 校验，避免嵌套数组报错）

## 1.3.3-plug

### Features
- **插件中心（本地导入）**：设置 → 检索后端 →「导入插件…」选择 zip 包；安检报告确认后安装到用户插件目录；支持卸载（当前后端先回退 local）
- **插件开发文档**：`docs/plugins/README.md`；设置页「开发文档」入口
- **安全检测**：manifest / 路径穿越 / SHA-256 / 协议版本静态检查；Windows Defender（MpCmdRun）尽力扫描，威胁则阻止安装
- **代码级解耦**：`appcore` + 历史 / 收藏 / 设置 / shell 面板分包；`main.go` 仅作组合根

### Notes
- 插件运行时仍为 **Sidecar 进程**（不含进程内 DLL / TS 引擎）
- 在线市场浏览与动态上传不在本版本范围

## 1.3.3

### Improvements
- **按键提示外观优化**：提示进一步缩小、半透明，文字按中英文长度自适应，避免遮挡屏幕
- **反馈渠道**：README 增加 Telegram 群链接，方便问题反馈

## 1.3.2

### Fixes
- **快速选择列表显示图片缩略图**：图片条目现在直接渲染 80×80 真实缩略图，不再只显示“[图片]”占位文字

## 1.3.1

### Features
- **快速选择浮窗**：全局快捷键（默认 `Ctrl+``）打开鼠标旁的「最近复制」列表；点击条目后自动填入打开浮窗前聚焦的输入框，失败时仅复制并保留提示
- **历史卡片间距**：历史列表两张卡片之间的距离略微拉大，阅读更清晰
- **Qt / Chromium 自动填入**：识别 Qt（微信）和 Chromium（QQ、VS Code 及其变体）自绘输入窗口，点击历史或快速选择条目后可直接粘贴到输入框

### Notes
- 浮窗支持中英文文案（`quickPickTitle` / `quickPickHint` / `quickPickEmpty`）
- 自动填入前会重新确认目标窗口与可编辑焦点，避免误粘贴

## 1.3.0

### Features
- **快捷键提示**：全局按下 **Ctrl+C / Ctrl+V / Ctrl+Z / Ctrl+S** 时，在鼠标旁弹出简短提示（复制 / 粘贴 / 撤回 / 保存），不抢焦点、鼠标可穿透，约 1.4 秒后自动消失
- **提示文案 i18n**：四个快捷键提示均接入中英文词条（Copied / Pasting... / Undone / Saved），切换界面语言后立即生效
- **设置页版本号**：设置 → 通用 标题行右侧以灰色显示当前软件版本号

## 1.2.3

### Features
- **窗口化分页**：历史 / 收藏列表始终只保留约 20 条（一页）；滚到底部加载更旧一页并回到顶部，滚到顶部加载更新一页并回到底部
- **查询 / 刷新 / 新捕获**：回到第一页
- **性能 / 内存**：缩略图缓存、列表限量、刷新节流，降低常驻内存占用

### Changes
- **插件精简**：仅保留本地检索、`meilisearch`（全文）、`redis`（缓存），移除 Elasticsearch / Memcached / mock 插件

### Fixes
- 向下翻页时列表不断弹回顶部
- 向上翻页后滚动条没有停在新一页底部

### Build
- UPX `--lzma` 压缩主程序（约 5.9MB）；关闭增量更新（deltas）避免下载卡住

## 1.2.2

### Features
- **单实例**：再次启动只唤起已有窗口
- **开机自启动**：设置 → 通用开关，立即保存
- **关闭按钮设置立即保存**；启动时恢复上次选择（询问 / 托盘 / 退出）
- **config.yaml**：启动时加载，仅填充尚未保存过的设置
- **快捷键字段**：输入框样式，支持录制 **Ctrl+`** 等组合
- **UPX 可选压缩**：主程序约 18MB → 约 7MB（`build.ps1`）

### Fixes
- 托盘右键菜单不再弹出两次；**退出一次生效**
- 设置页快捷键控件显示异常
- `config.yaml` 不再覆盖界面已保存的关闭行为

## 1.2.1

### Features
- **历史卡片图标操作**：右上角 复制 / 收藏 / 删除 图标按钮；已收藏为绿色实心星，再点取消收藏
- **去掉**文本/图片类型角标，仅显示时间
- **点击正文**：复制；若此前焦点在输入框则自动粘贴并最小化到托盘

## 1.2.0

### Features
- **热更新**：按 GitHub Release 标签（`vX.Y.Z`）签名校验更新；**仅手动**检查（托盘 / 设置 → 检查更新），官方更新窗口
- 公钥写入 `mygo.json`；私钥由 `build.ps1` 从本机 keygen 路径加载，不入库

## 1.1.0

### Features
- **Close button behavior** (Settings → General): choose **Ask**, **Minimize to tray**, or **Quit**
- **Plugin list** shows only the active backend by default; others under a collapsible
- **i18n**: zh/en JSON catalogs with runtime reload
- **Redis**: ACL user/password/db, TLS, timeouts, cache options
- **Fixes**: settings scroll-to-bottom, missing Sqlitecore crash
- **Build**: `build.ps1` (`mygo build` + strip), unified tray/taskbar icon
- Double-click tray opens the main window

## 1.0.0

### Features
- First release: history / favorites / tray hotkey / Sidecar search plugins / MIT license
