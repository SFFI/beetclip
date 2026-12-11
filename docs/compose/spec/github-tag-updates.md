---
feature: github-tag-updates
status: delivered
updated: 2026-07-12
source: feature/beetclip-v1
---

# GitHub Tag 热更新

## Report

**What was built** — MyGo Updater 接入 GitHub Release 标签（`SFFI/beetclip`）签名热更新：公钥写入 `mygo.json`、私钥仅存本机/环境变量；`DisableAutomaticChecks` 关闭后台轮询；托盘与设置页手动「检查更新」打开官方更新窗口；`build.ps1` 自动加载私钥并产出 `update-windows-amd64.json`。

**Verification** — `go test -count=1 ./...` PASS；`.\build.ps1` PASS（含密钥时生成更新清单与归档）；仓库无密钥文件；独立 Review PASS（`23b8d90`）。

## [S1] Problem

用户安装 BeetClip 后无法从 GitHub Release 标签（`vX.Y.Z`）获得签名热更新；需要可选的「检查更新」流程，且不希望启动时自动轮询消耗 GitHub API 配额。

## [S2] Design

### S2.1 更新源（GitHub tag）

- 使用 MyGo 内置 `mygo.Updater`：`mygo.json` 配置  
  `updates: { publicKey: "<mygo-update.pub 内容>", github: "SFFI/beetclip" }`  
- 应用读取 **GitHub Releases** 上标签如 `v1.2.0` 的正式版清单（跳过草稿/预发布）。  
- 构建时用私钥签名：`MYGO_UPDATER_PRIVATE_KEY`（或配置 `updates.privateKey`），`mygo build` 产出各平台 `update-*.json` 与归档。  
- **密钥**：`mygo keygen` 生成；**私钥不进仓库**，存密码管理器/CI Secret；公钥写入 `mygo.json`。丢私钥则已安装客户端无法再更新。

### S2.2 交互（用户已选：官方插件窗口 + 仅手动）

- `mygo.Use(updater.New(updater.Options{ DisableAutomaticChecks: true, ... }))`  
  → **关闭** 启动 10 秒后台检查与每日轮询。  
- 入口：  
  1. 菜单/托盘或应用菜单：`updater.MenuItem()` →「检查更新…」  
  2. 设置页按钮「检查更新」→ `updater.CheckForUpdates()`  
- 有新版时显示 Sparkle 式窗口：安装更新 / 稍后提醒 / 跳过该版本；下载校验签名后替换并可重启。  
- 开发构建（`mygo dev` / 无签名）`Enabled()==false`，手动检查会说明原因，不崩溃。

### S2.3 构建与发布契约

- `beetclip/build.ps1`：若环境有 `MYGO_UPDATER_PRIVATE_KEY` 则带更新签名构建；无密钥则构建但不写更新文件（并提示）。  
- 发布：打 tag `vX.Y.Z` → 带密钥 `mygo build`（或 `-upload`）→ GitHub Release 正式发布，附带 `update-windows-amd64.json` 与安装包/归档。  
- `CHANGELOG.md` 须含该版本章节（`## 1.2.0` 或 `## [1.2.0] - date`），供更新窗口展示发布说明。

### S2.4 错误行为

- 离线 / API 限流：Check 返回错误 → 插件窗口提示失败，应用继续运行。  
- 签名校验失败：拒绝安装，保持原版本。  
- 未配置 updates / 无密钥构建：`Enabled()` false，UI 明确说明。

## [S3] Out of Scope

- 启动自动检查、定时轮询（用户选择仅手动）  
- S3 / 自建更新服务器（可后续 `updates.url` 扩展）  
- 移动端更新  
-  beta 通道 UI（可后续 `SetPrereleases`）

## Tasks

- [x] T1: 生成更新密钥对，公钥写入 mygo.json，私钥路径写入构建说明（不入库） — acceptance: `mygo.json` 含 `updates.publicKey` 与 `github: "SFFI/beetclip"`；仓库无私钥 (covers: S2.1)
- [x] T2: 接入 `updater.New`（DisableAutomaticChecks）+ 设置页「检查更新」+ 菜单项 — acceptance: 仅手动触发检查；启动无后台 Check (covers: S2.2)
- [x] T3: build.ps1 / README / CHANGELOG 支持签名构建与发布步骤 — acceptance: 文档含 keygen、私钥 env、tag 发布清单 (covers: S2.3)
- [x] T4: 验证 — acceptance: `go test ./...` 通过；`go tool mygo vet`/build 通过；无密钥时应用可启动且手动检查给出明确提示 (covers: S2.4)

## Journey log

- 发布新版本时须把 CHANGELOG 条目放到对应 `## X.Y.Z` 章节（不能只留 Unreleased），更新窗口才能显示发布说明。
- 私钥在 `%AppData%\mygo\update-keys\mygo-update.key`，`build.ps1` 自动加载；勿写入仓库。
