# 真好看 项目基本情况

> 给后面继续开发的人：项目是什么、代码在哪、怎么构建验证、现状与欠账。
> 功能描述与更新日志看 `README.md`，开发约定看 `AGENTS.md`，本文只记结构、链路和状态。

## 一句话概述

原生 iOS / macOS 短剧应用：站源请求、解析、播放、解密全在设备上完成。双端 SwiftUI 应用共用 `ios_native/ZhenHaokan` 一套 Swift 源码，下层是 Go 核心（`native/core`），JS 站源模块跑在内置 goja 运行时（`native/modulecore`）里。

## 版本与标识

- 当前 1.6.1；macOS 构建号 **110** / iOS 构建号 **76**（2026-12-27 发版）。
- 更新服务器 `https://us.csqapp.xyz/zhenhaokan/`（ssh 别名 `us`，目录 `/var/www/zhenhaokan/`）：`native-mac.json` 供 mac 应用内更新；`native-ios.json` / `native-ios.plist` 留给 iOS OTA，当前关闭不用。
- 在机 bundle 标识：iOS `com.chenshengquan.zhenhaokan.RJ8PT64JWW`（不一致会变第二个 App）；macOS `com.chenshengquan.zhenhaokan.mac`。
- GitHub 镜像 `https://github.com/caaaan0415/zhenhaokan`，commit / push 只在明确要求时执行。

## 目录结构

| 目录 | 内容 |
| --- | --- |
| `ios_native/` | iOS / iPad SwiftUI 应用 `ZhenHaokan`；`ZhenHaokanUITests/` 是唯一的 UI 测试（开播弹幕链路） |
| `macos_native/` | macOS SwiftUI 应用 `ZhenHaokanMac`，project.yml 复用 `ios_native/ZhenHaokan` 源码 |
| `native/core/` | Go 核心（`duanjuapp/native/core`）：`nativeDispatch` 全 action、内置站源（红果 mobileV5 主链路、黄果、黄豆等）、下载、播放流服务器、红果弹幕 |
| `native/modulecore/` | 内置 goja 运行时：加载 `native/modulecore/bundled/<id>/` 的 JS 站源（`manifest.json` + `main.js`），模块的播放 / 弹幕 / 下载 |
| `native/bridge/` | FFI 入口 `DuanjuRequest` / `DuanjuFree` |
| `native/cmd/macos_updater/` | macOS 更新助手，打进 app 内置 |
| `ios/DuanjuCore/` | `native/core` 编出的 `DuanjuCore.xcframework`，iOS 应用链接它（生成物，不入库） |
| `scripts/` | 构建 / 打包 / 上传 / 收尾脚本；`hg-playback.json` 是红果远程播放参数的源文件 |
| `dist/` | 发版产物：DMG / ipa / 清单 / SHA256SUMS |
| `.work/` | 构建缓存、日志、截图、临时探针（隐藏目录，聚焦搜索不索引） |

## 运行链路

1. **Swift → Go**：`CoreAPI` 拼 JSON → `CoreClient` → FFI `DuanjuRequest` → `native/core/app_runtime.go` 的 `nativeDispatch` 按 `action` 分发（catalog / detail / resolve / danmaku / preload / downloads…）。读取类 action 带 `session` + `sequence` 做互取消；弹幕和预加载各自独立会话，不互相取消。
2. **站源**：红果不走模块，在 `provider_hongguo_*.go`（备忘见 README「红果取流备忘」）；其余频道经 `module_bridge.go` 桥到 modulecore 加载 bundled JS 模块。
3. **播放**：`resolve` 回 `PlaybackPlan`（session、媒体地址、CENC key、`danmakuId`）；Swift 侧 `PlayerModel.performLoad` 对 CENC 视频先用 FFmpegKit 解到缓存（`FFmpegDecoder.clearMedia`）再交给 AVPlayer；媒体地址走本地流服务器（`app_stream.go`）代理改写，预加载可预热首段。
4. **弹幕**：只有红果有。`PlayerModel.maybeLoadDanmaku` 按 30 秒一窗拉取（2 秒节流）；核心侧按 `playbacks[session]` 取该集弹幕 ID 请求评论接口（`ui_playback_danmaku.go`，成功缓存 5 分钟 / 失败 15 秒）。弹幕是前台优先级（开播时封面和预加载在抢并发）；一集内失败提示只弹一次，之后静默重试。
5. **连播**：开播约 2 秒后 `schedulePreload` 预取下一集；播完 `playPrepared` 用预载秒切，跨季走 `continueAcrossSeason`。
6. **更新**：mac 应用内自动更新读 `native-mac.json` + `ZhenHaokanUpdater`；iOS 关闭 App 内推送（免费账号 OTA 装不上），设置只显示当前版本，手动装覆盖。

## 构建与验证

```bash
# iOS（本机：Xcode + xcodegen；模拟器 iPhone 18 Pro / iOS 27.0；真机走 devicectl）
python3 scripts/build_ios_native.py --simulator        # 模拟器构建安装
python3 scripts/build_ios_native.py --device --install # 真机（需解锁并信任）
python3 scripts/build_ios_native.py --ipa              # 打 ipa
# macOS
python3 scripts/build_macos_native.py                  # 编译
python3 scripts/package_macos_native.py --notes "…"    # DMG + native-mac.json
python3 scripts/publish_macos_native.py                # 上传并回读清单
python3 scripts/publish_ios_native.py --notes "…"      # ipa + 清单上传
python3 scripts/build_download_page.py                 # 下载页静态后备 index.html（实时页由 API 渲染）
python3 scripts/deploy_download_api.py                 # 部署/更新下载 API：实时页面 + 删除（systemd）
# Go（单测 + 活网探针）
cd native && go test ./...
# iOS UI 测试（开播弹幕链路）
xcodebuild test -project ios_native/ZhenHaokan.xcodeproj -scheme ZhenHaokan \
  -destination 'platform=iOS Simulator,name=iPhone 18 Pro,OS=27.0' \
  -only-testing:ZhenHaokanUITests/DanmakuLaunchUITests
# 收尾
python3 scripts/finish_task.py --message "…"           # 必要文件与残留产物校验
```

发版前把两个 `project.yml` 的 `CURRENT_PROJECT_VERSION` 各加一（mac 靠它提示更新）。改完双端都要能编过：iOS 模拟器 + macOS。

## 关键代码位置

| 要改什么 | 去哪看 |
| --- | --- |
| 播放 / 弹幕 / 预加载 / 换集逻辑 | `ios_native/ZhenHaokan/Features/Player/PlayerModel.swift` |
| 播放器界面 / 控制条 | 同目录 `PlayerScreen.swift`、`PlayerControls.swift` |
| 弹幕渲染 / 逐帧画面滤镜 | `PlayerSurface.swift`（`videoPictureComposition` 在模拟器直接返回 nil） |
| CENC 解密与缓存 | `FFmpegDecoder.swift` |
| 核心 action 分发、playbacks 会话表 | `native/core/app_runtime.go` |
| 红果弹幕评论接口 | `native/core/ui_playback_danmaku.go`、`app_danmaku.go` |
| 模块播放 / 弹幕桥接 | `native/core/module_bridge.go`、`native/modulecore/app_playback_routes.go`、`app_danmaku.go` |
| 红果取流 | `native/core/provider_hongguo_*.go`（备忘在 README） |
| 红果预约与上线提醒 | `native/core/provider_hongguo_account.go`（uncover_subscribe 新增 / subscribe 列表）、`ios_native/ZhenHaokan/Support/ReservationCenter.swift`、播放器 `upcomingSeason` / `toggleReserve`（`PlayerModel.swift`、播完弹窗 `PlayerScreen.swift`） |
| 下载与弹幕离线缓存 | `native/core/app_downloads.go`、`app_download_*.go`、`modulecore/app_danmaku.go` |
| 设置 / 账号 / 发现 / 库 | `ios_native/ZhenHaokan/Features/{Settings,Account,Discover,Library}/` |
| 双端 sheet 与窗口 chrome | `ios_native/ZhenHaokan/App/MainTabs.swift`、`Design/PlatformChrome.swift` |

## 现状与欠账

- 110/76 已发（1.6.1）：红果多季剧预约与横幅修复——core 补 `uncover_subscribe` 新增预约接口与预约列表 `releaseStatus`；播完弹窗在下一季待上线时加「预约 / 已预约」按钮；`ReservationCenter` 在启动 / 回前台 / 登录 / 预约后检查预约列表，待上线转已上线弹顶部横幅直达播放，首跑静默 seeding，状态落 `reservation-state.json`。修「剧更新系列后重开 App 收不到横幅」：启动强制执行一次检查（不被落盘的 10 分钟节流挡住）、未查看横幅 ID 落盘 `pending` 跨重启保留、预约后立即强刷列表、本地预约标记只在服务端报已上线时清除。DMG `zhenhaokan-native-1.6.1+110-macos-arm64.dmg` 与 ipa `zhenhaokan-native-1.6.1+76-ios.ipa` 已上传更新服务器（回读 110/76）；重开 App 收横幅待真机对照确认。
- 78/50 已发：修开播弹幕加载错误（首条弹幕前台优先级、核心预算 20 秒、超时中文提示、一集只弹一次后静默重试）、mac 设置返回按钮移到标题旁并隐藏底栏工具栏、模拟器跳过滤镜链（逐帧 CI 滤镜会让 HEVC item 直接失败，真机与 Mac 不受影响）。mac 78 装入 `/Applications` 启动正常。
- 待用户对照确认：弱网真机是否不再弹弹幕错、mac / 手机更新提示、画面调整与弹幕观感。
- UI 测试只覆盖开播弹幕一条链路；锁屏、画中画、折叠屏、后台连播仍靠真机验收。
- 活网探针（`probe_danmaku_test.go`、红果搜索探针）依赖站点当前状态，偶发失败先重跑一次再判定。
- 已知取舍：弹幕每窗只取服务器第一页（`has_more` 不翻页），热门剧首窗可能不全；模块站源当前都没有弹幕接口。
- 1.6.1+110/76 与 1.6.0 构建 70–75 的全部改动（手势修正、下载就地解密与清单大小校正、追更随解锁收窄与补查、横滑进度、下载列表页服务端脚本）已 commit 并推 GitHub 镜像（`16df61a`）。
