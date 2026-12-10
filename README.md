# 真好看（iOS / macOS 原生版）

站源请求、解析、播放解密都在设备端完成，不依赖旧短剧库程序或远程自建服务。本仓库只维护原生 iOS 和 macOS 两个 App，共用同一份 SwiftUI 源码和同一个 Go 核心。

| 平台 | 应用 | 说明 |
| --- | --- | --- |
| iOS / iPadOS | `ios_native/` → `真好看`（`com.chenshengquan.zhenhaokan`） | iPhone、iPad、iPhone Duo；SwiftUI + Liquid Glass + AVKit |
| macOS | `macos_native/` → `真好看`（`com.chenshengquan.zhenhaokan.mac`） | 与 iOS 共用 `ios_native/ZhenHaokan` 源码，只在平台差异处分支 |

## 目录

```
ios_native/             iOS 应用（SwiftUI）
macos_native/           macOS 应用工程 + 图标 + Info.plist
native/core             Go 核心：站源、取流、解密、下载、账号
native/bridge           FFI 入口（DuanjuRequest / DuanjuFree）
native/modulecore       guoapp-modules 的 goja 运行时
native/modulecore/bundled/  随包发布的 JS 站源模块
native/cmd/macos_updater     macOS 自动更新助手
ios/DuanjuCore          由 native/core 编出的 xcframework（生成物，不入库）
scripts/                构建、打包、上传、收尾同步
```

## 构建与安装

需要 Xcode 27.2、XcodeGen、Go；首次构建前本机要跑过一次 Flutter 版依赖，让 FFmpegKit 落到 pub 缓存（构建脚本会自动链接所需 framework）。

构建产物统一放在隐藏目录 `.work/`：聚焦搜索和 Launchpad 不索引隐藏目录，安装和调试时不会出现一堆同名的「真好看」副本。

### iOS

```bash
python3 scripts/build_ios_native.py --simulator          # 模拟器
python3 scripts/build_ios_native.py --device --install   # 真机安装（手机需解锁）
```

真机安装受免费描述文件 3 个应用上限限制；Debug 包只能从 Xcode / devicectl 拉起，要长期从主屏幕打开请用 Release 配置。

### macOS

```bash
python3 scripts/build_macos_native.py --run               # 构建并启动
```

产物在 `.work/macos-native/DerivedData/Build/Products/Debug/真好看.app`，可以拷到「应用程序」。开发构建用本机开发者证书签名，首次打开可能需要在「系统设置 › 隐私与安全性」里放行。

### macOS 自动更新

- 启动 3 秒后自动检查一次，菜单「真好看 › 检查更新…」可手动检查。
- 清单默认读 `https://us.csqapp.xyz/zhenhaokan/native-mac.json`，失败再试 GitHub `caaaan0415/guoapp` 的 Release。字段与 Flutter 版一致：`version`、`build`、`notes`、`min_build`、`macos.url`、`macos.sha256`。
- 构建号比本机大才提示；点更新后下载 DMG、核对 SHA-256，由内置的 `ZhenHaokanUpdater.app` 等应用退出后挂载 DMG、替换「应用程序」里的旧版本并重新打开。安装在 `/Applications` 之外时会装到 `/Applications/真好看.app`。
- 发版：

```bash
python3 scripts/package_macos_native.py --notes "本次更新说明"
python3 scripts/publish_macos_native.py
```

`publish_macos_native.py` 用 SSH 别名 `us` 上传到 `/var/www/zhenhaokan/`（线上 `https://us.csqapp.xyz/zhenhaokan/`），并回读清单核对构建号和 sha256。每次发版把 `macos_native/project.yml` 的 `CURRENT_PROJECT_VERSION` 加一。

排查更新可以用启动参数跑一次无人值守安装，过程写进 `~/Documents/update.log`：

```bash
open -n /Applications/真好看.app --args -updateDiagnostics YES
```

## 功能

- **发现**：左上角「真好看」切换频道，右边搜索。红果频道是「全屏大图 + 推荐 / 漫剧 / AI 剧」，其他频道是「大图 + 海报列表」，带分类、翻页和下拉刷新。红果推荐按书城顺序翻页，漫剧和 AI 剧走分类页。轻点海报播放或续播，长按弹片源菜单。
- **大图静音预览**（设置 › 发现）：打开后，顶部这张大图会自动播放一段**静音**的预览画面——取该剧的续播集（没有记录就第 1 集），循环播放，只有当前显示的那一张会播，离开发现页或切到别的剧就停。所有频道都生效：其他站源直接播；红果的 CENC 加密视频会先经 FFmpegKit 解密再播。低电量模式下跳过，失败原因写在 `Documents/player.log`。默认关闭。
- **频道解锁**：默认只显示红果，密码 `0415`，只对本次打开有效。iOS 长按标签栏 3 秒；macOS 长按左上角「真好看」3 秒、菜单栏「频道 › 解锁其他频道…」（`⇧⌘U`）或设置里的入口。解锁前单击「真好看」会提示解锁方式。
- **我的**：「历史 / 收藏 / 点赞 / 预约」四态 + 继续观看；历史合并本机记录与红果云端记录，云端列表需要登录；未解锁时只显示红果内容。
- **下载**：详情页选集入队，下载中 / 已完成、暂停 / 继续 / 删除、空间统计、已完成离线播放；未解锁时同样只显示红果。
- **播放**：AVPlayer + 自定义控件，选集、倍速、画面比例与亮度、弹幕、上下集、进度记忆、画中画（iOS）、后台音频。弹幕只有红果有：其他站源没有弹幕接口，点「弹幕」会提示「当前片源没有弹幕，红果才有」；红果取弹幕失败时按钮同样不会亮起。弹幕画在控制层之上，不会被顶部渐变压暗，并按 30 秒一窗拉取，热门剧一集有几十到上百条，冷门剧可能一条都没有。播放开始约 2 秒后预取下一集，切集和连播更快。红果的 CENC 视频先用 FFmpegKit 解到缓存再交给 AVPlayer，首次播放有短暂准备。
- **账号**：红果扫码 / 短信登录，登录后启用收藏、点赞、预约与云端历史；账号资料只有混淆 uid 时会自动补取数字用户编号。

## 站源

红果由 Go 核心直接实现；其余站源是 `guoapp-modules` 组织发布的 JS 模块，运行时由内置 goja 在设备上执行，不上传数据。

| 频道 | 模块 | 备注 |
| --- | --- | --- |
| 剧果 | `huangju` | |
| 帝果 | `dsd` | 成人向分类视频 |
| 黄果 · 视频 | `huangguo-video` | |
| 黄果 · AI | `huangguoai` | |
| 黄果 · 旧版 | `huangguo-old` | 站点访客登录偶发限流（4007），稍后重试 |
| 黄豆 | `huangdou` | 默认不在菜单里 |
| 笔盒 | `beabox` | |
| 短剧one | `duanju-one` | |
| 禁果短剧 | `jinguoduanju` | |
| 爱看机器人 | `ikanbot` | 聚合搜索式源 |
| 青空 | `sorani` | 需要登录青空账号才能播放 |
| 潮流AV | `chaoliu` | |
| Hanime1 | `hanime1` | 日本 IP 无法访问 |
| MissAV | `missav` | |

增删模块：把 `manifest.json` 与 `main.js` 放到 `native/modulecore/bundled/<id>/`（从对应仓库 tag 下载并核对 sha256），再同步 `native/core/module_bridge.go` 的别名表和 `ios_native/ZhenHaokan/Features/Source/SourceCatalog.swift` 的频道枚举。播不了的模块不要留在频道列表里。

## 红果取流备忘

- 播放主链路是 mobileV5：先注册独立设备，再请求 `https://api5-normal-sinfonlinea.fqnovel.com/novel/player/multi_video_model/player/v1`，query 用 `74332` / `7.4.3.32` / `channel=update_64` / `pv_player=74332`，必须保留 `X-Helios` 与 `X-Medusa`（缺任一个服务端返回 200 空正文）；空包再试 `sinfonlineb/player/v1` 与 preload。
- 目录、详情、搜索仍用 `73932` / `7.3.9.32` / `xiaomi_8662_64` 那套签名；红果搜索是 `GET /reading/bookapi/search/tab/v/`，`tab_type=29`。
- 官网只在 `publicVideoSeo` 对上当前集时使用该集自己的公开地址，否则保持失败。
- 官方接口受风控影响，取流失败时 App 会显示重试和换源，不伪造成功。

## 验证状态（开发快照）

- iOS：模拟器已走通发现、详情、我的、下载、播放（解密后画面正常）、全屏、搜索、二维码登录；真机 iPhone Duo 已安装并对照外屏单栏、内屏分栏、播放和横屏全屏。
- macOS：已走通发现页、各频道目录、播放取流与画面渲染、窗口内播放页与返回、自动更新（构建号 8 → 9 从线上清单下载、校验、替换、重开）。
- 未验证：macOS 的画中画与 AirPlay（未实现）、青空账号登录、iPhone Duo 部分折叠姿态、连续播完多集。
- 2026-12-09 界面改动是开发快照，只做了编译检查，还没有在手机和 Mac 上对照：我的页下拉刷新和删除后立刻更新、发现页更多按钮去掉系统箭头、播放菜单去掉切换片源、Mac 全屏隐藏标题和折叠按钮、大图静音预览开关立即生效、手机横竖切换时发现页按当前宽度重排且标签留在底部。
- 2026-12-09 后台连播是开发快照，只做了编译检查，还没有在手机上对照：自动下一集如果已经预取，会直接换上下一集继续播，不再先清空播放器；音频类别只设置一次。
- 2026-12-09 发现页大图在 Mac 上把介绍和播放、点赞、收藏下移并收掉底部黑边，分享已去掉，更多只留省略号。点赞若服务端已有记录（返回「重复操作」）按成功处理，打开发现页会按点赞列表点亮红心。iPhone Duo 半折叠时播放页上半铺满画面，折痕下半按参考播放器排：左右是亮度、音量，中间是快退、上一集、播放、下一集、快进，播放键加大，进度贴在底部，选集和倍速仍在进度上方。界面和半折叠是开发快照：半折叠没有在 iPhone Duo 上对照。点赞写入用本机账号对过一次未点赞的剧，成功后已取消。
- 2026-12-10 播放页弹幕按播放时间连续移动。红果多季剧从官方系列列表读取季号，选集里可以查看并切换；当前季最后一集播完且开着自动下一集时进入紧邻的下一季第 1 集，第 1 集也可以退回上一季最后一集。还没上线或不能播的季只显示、不自动开播。系列列表失败不会挡住本集播放。这一项只做了编译检查，还没有在手机上对照。
- 2026-12-11 红果系列列表返回空包时不再更换已注册设备，系列请求改到画面开始播放之后。取流接口未改。macOS 构建号 21。只做了编译检查，还没有在手机上对照取流。
- 解密缓存最多保留 6 个文件，空间不足时按最近使用清理。

## 许可

本项目以 GPL-3.0 发布。站源模块来自 [guoapp-modules](https://github.com/guoapp-modules)（GPL-3.0），FFmpegKit 为 GPL 构建，仅用于设备端解密与转码。
