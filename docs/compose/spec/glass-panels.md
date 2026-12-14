---
feature: glass-panels
status: delivered
updated: 2026-07-13
source: feature/glass-panels
---

# 玻璃面板样式（卡片 + 顶栏）

## Report

**What was built** — 档 A：历史/收藏卡片与顶栏使用 MyGo `glass.Glass` 材质（去实心填充，圆角玻璃）；未改 Absolute 工具栏/对话框/Group。分支 `feature/glass-panels`，不并入 `feature/beetclip-v1`。

**Verification** — `go build` PASS；`go test -count=1 .` PASS；`build.ps1 -NoUPX` PASS（约 20MB 未压缩）；独立 Review PASS（`9287a55`）。

## [S1] Problem

界面为不透明色块卡片与普通顶栏，缺少 MyGo 官方 Liquid Glass 的通透质感。

## [S2] Design

### S2.1 范围（用户已选 A）

- **历史 / 收藏列表卡片**：`cardSt` 改为 `Material(glass.Glass{})` + 圆角，去掉实心 Surface 填充与硬边框（保留必要间距）
- **顶栏**（标题 + 状态 + Segmented Tabs）：玻璃条，可选轻量 `ScrollEdge` 或普通 `Glass`
- **不包含**：悬浮 Absolute 工具栏重构、对话框玻璃、`glass.Group` 融合、桌面透视窗口

### S2.2 技术契约

- 依赖：`github.com/egoist/mygo/plugins/glass`（已在 go.mod 的 mygo 内）
- 用法：`ui.Column().Style(...).Material(glass.Glass{})`；卡片 `Radius` 与玻璃一致
- 玻璃透出**同窗口内先绘制的下层内容**；列表在下、顶栏在上时顶栏效果最好——若现结构为 Column 直排，顶栏改为 Absolute 叠在内容区上，或接受顶栏透出窗口背景（背景仍为主题色）
- 系统「降低透明度」时 glass 自动回退为不透明 Surface（无需额外代码）
- 二进制：glass 着色器链接进主程序，体积增量预期 &lt;1MB（UPX 后更小）

### S2.3 验收行为

- 历史/收藏卡片呈半透明磨砂玻璃，文字仍可读
- 顶栏有玻璃/磨砂感，与卡片风格统一
- `go test ./...` 通过；应用可启动；深色模式可读

## [S3] Out of Scope

- 桌面背景透视（窗口材质）
- 完整悬浮工具栏 + ScrollEdge 滚动融合（档 B）
- 对话框 / 设置分组玻璃、`glass.Group`
- 非 Windows 平台专项调优

## Tasks

- [x] T1: 引入 glass，历史/收藏卡片改为 Glass 材质 — acceptance: 卡片为磨砂玻璃且文案可读 (covers: S2.1)
- [x] T2: 顶栏（标题/状态/ Tabs）玻璃化 — acceptance: 顶栏与卡片风格一致，布局不破 (covers: S2.1)
- [x] T3: 构建与回归 — acceptance: `go test ./...` 通过；`build.ps1` 产出可启动 (covers: S2.3)

## Journey log

- 独立分支 `feature/glass-panels`（按用户要求不并入正式线）。
- 顶栏采用 Column 内玻璃条（spec 允许的替代方案），非 Absolute 悬浮栏。
- glass 着色器使未压缩体积约 18.8→20MB；UPX 后仍可压回约 6MB 量级。
