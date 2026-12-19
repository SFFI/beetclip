---
feature: windowed-pagination
status: delivered
updated: 2026-12-19
source: feature/beetclip-v1
---

# 窗口化分页（列表始终保留两页）

## Report

**What was built** — 首次进入只加载第一页（20 条）；继续下滑后列表每次保留两页数据（2 × 20 = 40 条）：下翻时丢弃上一页并加载更旧的一页，上翻时丢弃下一页并加载更新的一页；通过滚动偏移补偿让重叠的一页保持在原位置，滑到边界不跳页。查询/刷新回到第一页窗口。

**Verification** — go build PASS；go test ./... PASS；go vet PASS；build.ps1 PASS。

## [S1] Problem

单页替换会让视口整体跳走；无限追加又会让已加载条目不断堆积。

## [S2] Design

### S2.1 行为

- `pageSize=20`，滚动后的窗口保留 `pagesPerView=2` 页，即最多 **40 条**数据
- 初始 / 查询 / 刷新 / 新捕获：只加载第一页（offset=0，limit=20）
- **下翻**至底部附近：窗口未满两页时追加下一页（不丢弃）；已满两页时丢弃窗口第一页（较新的一页）并追加下一页（更旧的一页），窗口起点 `offset += 20`
- **上翻**至顶部附近：丢弃窗口最后一页（较旧的一页），请求并前插上一页（更新的一页），窗口起点 `offset -= 20`
- 到达最新或最旧边界时为空操作，不改变当前窗口
- **滚动锚定**：下翻时新滚动位置 = 旧位置 − 被丢弃页高度；上翻时新滚动位置 = 旧位置 + 被前插页高度，重叠页在视口中保持原位，不跳页
- 换页后 500ms 冷却，避免同一次滚轮惯性连续触发

### S2.2 契约

- `store.ListPage(query, favorites, limit, offset)`：每次只请求一页 `limit=20`
- `listOffset` / `favOffset` 记录窗口第一页的起点（按 pageSize 对齐）
- `slideWindow(delta, favorites)`：历史/收藏共用两页滑动逻辑
- `rowMetrics`：记录已布局行的实测高度与行间距，用于在前插页尚未布局时计算偏移；缺失时由 `restoreAfterPrepend` 在下一帧布局后校正
- 阈值：上翻 Y<=80；下翻 Y>=MaxY-480

## [S3] Out of Scope

- 虚拟滚动 / 预取双缓冲
- 横向分页

## Tasks

- [x] T1: 历史列表两页滑动窗口 (covers: S2.1)
- [x] T2: 收藏列表同规则 + 查询重置 (covers: S2.1)
- [x] T3: 滚动锚定与构建回归 (covers: S2.2)

## Journey log

- 本地窗口化：UI 只保留一页，避免追加导致的内存与渲染堆积。
- 修复下翻时不断弹回顶部：换页冷却 + 已在第一页时上翻为空操作。
- 滚动落点随方向：下翻回顶、上翻回底（placeWindow）。
- 调整为**每次保留两页**：切换时去掉上一页或下一页并加载下一页或上一页，重叠页保持原位、不跳页。
- 首次进入只加载第一页 20 条，避免启动数据量偏大；滑到底部再补下一页。
