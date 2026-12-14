---
feature: glass-panels
status: delivered
updated: 2026-07-13
source: feature/glass-panels
---

# 玻璃面板样式（卡片 + 顶栏 + 桌面透视）

## Report

**What was built** — 档 A 玻璃卡片与顶栏 + **桌面透视**：`WindowOptions.Transparent` + `VibrancyAcrylic`，根视图背景透明；卡片/顶栏 `glass.Glass`。分支 `feature/glass-panels`（不并入正式线）。

**Verification** — `go build` PASS；`go test -count=1 .` PASS；`build.ps1 -NoUPX` PASS；独立 Review PASS（`9287a55`，透视为后续 amendment）。

## [S1] Problem

界面为不透明色块卡片与普通顶栏，缺少 Liquid Glass 通透质感；且窗口不透明，无法看到桌面。

## [S2] Design

### S2.1 范围（档 A + 桌面透视）

- **历史 / 收藏列表卡片**：`Material(glass.Glass{})` + 圆角，去掉实心填充
- **顶栏**：玻璃条
- **桌面透视（Amendment）**：
  - `WindowOptions.Transparent = true`
  - `WindowOptions.Vibrancy = mygo.VibrancyAcrylic`（Windows 11：系统模糊桌面/背后内容；失败则退化为纯透明）
  - 根视图 `pageStyle` 使用 `s.Background(s.Transparent)`，避免整窗实心底盖住桌面
- **不包含**：悬浮 Absolute 工具栏重构、对话框玻璃、`glass.Group`

### S2.2 技术契约

- `plugins/glass`：`Material(glass.Glass{})` 采样**窗口内**下层；桌面透视主要靠 **窗口 Transparent + Vibrancy**（系统材质）
- MyGo 文档：Windows 原生 UI 透明窗口在未绘制处透出背后内容；带材质时由系统绘制 Mica/Acrylic
- 「降低透明度」时 Vibrancy/glass 回退不透明（系统/插件行为）
- 体积：glass + 材质略增，UPX 后仍约 6MB 量级

### S2.3 验收行为

- 卡片与顶栏为玻璃质感，文字可读
- 窗口空白区域能看到桌面（或系统 Acrylic 模糊）
- `go test ./...` 通过；应用可启动；深色/浅色模式可读

## [S3] Out of Scope

- 完整悬浮工具栏 + ScrollEdge（档 B）
- 对话框 / `glass.Group`
- 非 Windows 专项调优

## Tasks

- [x] T1: 引入 glass，历史/收藏卡片改为 Glass 材质 — acceptance: 卡片为磨砂玻璃且文案可读 (covers: S2.1)
- [x] T2: 顶栏（标题/状态/ Tabs）玻璃化 — acceptance: 顶栏与卡片风格一致，布局不破 (covers: S2.1)
- [x] T3: 构建与回归 — acceptance: `go test ./...` 通过；`build.ps1` 产出可启动 (covers: S2.3)
- [x] T4: 桌面透视 — acceptance: 窗口 `Transparent`+`Vibrancy`，根背景透明，空白处可见桌面/系统模糊 (covers: S2.1)

## Journey log

- 独立分支 `feature/glass-panels`（不并入正式线）。
- 顶栏为 Column 内玻璃条（spec 允许）。
- Amended：用户追加桌面透视（S2.1 / T4）。

