---
feature: windowed-pagination
status: delivered
updated: 2026-07-13
source: feature/beetclip-v1
---

# 窗口化分页（列表仅保留一页）

## Report

**What was built** — 历史/收藏始终约 20 条；下翻换更旧一页（旧页移出 UI），上翻回更新一页；查询/刷新回第一页。

**Verification** — go build PASS；go test ./... PASS；go vet PASS；uild.ps1 PASS。

## [S1] Problem

无限追加分页会让已加载条目堆积在 UI 与内存中。

## [S2] Design

### S2.1 行为

- 历史 / 收藏列表 UI 始终约 **pageSize=20** 条（当前窗口）
- **下翻**至底部附近：offset += 20，**替换**当前列表
- **上翻**至顶部附近：offset -= 20（下界 0），替换列表
- 查询 / 刷新 / 新捕获：offset=0（第一页）
- **下翻**换页后滚动条回到**最顶部**（ScrollTo 0,0），从更旧一页的第一条继续读
- **上翻**换页后滚动条回到**最底部**（ScrollTo 0,math.MaxFloat32），从更新一页的最后一条继续读
- 换页后 500ms 冷却，避免同一次滚轮惯性触发反向翻页

### S2.2 契约

- store.ListPage(query, favorites, limit, offset)
- listOffset / avOffset 记录窗口起点
- 阈值：上翻 Y<=80；下翻 Y>=MaxY-480

## [S3] Out of Scope

- 虚拟滚动 / 预取双缓冲
- 横向分页

## Tasks

- [x] T1: 历史列表窗口化翻页 (covers: S2.1)
- [x] T2: 收藏列表同规则 + 查询重置 (covers: S2.1)
- [x] T3: 构建与回归 (covers: S2.2)

## Journey log

- 本地窗口化：UI 只保留一页，避免追加导致的内存与渲染堆积。
- 修复下翻时不断弹回顶部：换页冷却 + 已在第一页时上翻为空操作。
- 滚动落点随方向：下翻回顶、上翻回底（placeWindow）。
