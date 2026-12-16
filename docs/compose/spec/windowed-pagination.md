---
feature: windowed-pagination
status: in-progress
updated: 2026-07-13
source: feature/beetclip-v1
---

# 窗口化分页（列表仅保留一页）

## Report
[Not finalized yet]

## [S1] Problem

无限追加分页会让已加载条目堆积在 UI 与内存中；用户希望始终只保留当前一页，上下翻页时替换。

## [S2] Design

### S2.1 行为

- 历史 / 收藏列表 UI 始终约 **pageSize=20** 条（当前窗口）
- **下翻**至底部附近：加载**更旧**的一页（offset += 20），**替换**当前列表（旧页移出 UI）
- **上翻**至顶部附近：加载**更新**的一页（offset -= 20），替换列表
- 查询 / 刷新 / 新捕获：重置为 offset=0（第一页）
- 内存上限：约 20 条 + 缩略图缓存

### S2.2 契约

- store.ListPage(query, favorites, limit, offset) 已具备 OFFSET
- listOffset / avOffset 记录窗口起点；下界 0
- 换页后 ScrollTo(0,0)，避免停在错误位置

## [S3] Out of Scope

- 虚拟滚动 / 双缓冲预取
- 横向分页

## Tasks

- [ ] T1: 历史列表窗口化翻页 — acceptance: 下翻 20 条后旧 20 条消失；上翻能回到上一页 (covers: S2.1)
- [ ] T2: 收藏列表同规则 + 查询重置 — acceptance: 收藏窗口化；搜索回到第一页 (covers: S2.1)
- [ ] T3: 构建与回归 — acceptance: go test ./... 通过 (covers: S2.2)

## Journey log
None
