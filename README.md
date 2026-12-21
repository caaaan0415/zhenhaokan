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
python3 scripts/build_ios_native.py --ipa --configuration Release   # 打 ipa
```

`--ipa` 走 Release 真机构建，产物在 `dist/ios-native/zhenhaokan-native-<版本>+<构建号>-ios.ipa`，同时写 `SHA256SUMS.txt`。真机安装受免费描述文件 3 个应用上限限制；Debug 包只能从 Xcode / devicectl 拉起，要长期从主屏幕打开请用 Release 配置。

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

### iOS 更新（已关闭 App 内推送）

- iOS **不再在 App 内检查或推送更新**：`UpdateService` 在 iOS 上不请求清单、不打开 `itms-services`，设置里的「更新」区只显示当前版本，启动也不再静默检查。
- OTA 装不上的原因是签名类型，不是服务器或清单问题（清单、ipa 地址、bundle 标识、构建号都核对过）：当前 ipa 用免费账号签，`codesign` 身份是 `Apple Development: … (VJSLW83NKU)`，内嵌描述文件是 `iOS Team Provisioning Profile`、`get-task-allow = true`、没有 `ProvisionsAllDevices`，属于 **Development（开发）** 签名。`itms-services` 安装只接受 **Ad Hoc**（Distribution 描述文件带 `ProvisionedDevices`、`get-task-allow = false`）或 **企业 In-House**（`ProvisionsAllDevices`）签名的包，开发签名的包会被系统的安装服务直接拒绝，所以点了没反应或提示无法安装。Ad Hoc / TestFlight 都需要付费开发者账号（$99/年），免费个人团队只能建 Development 描述文件。
- 免费账号的另一处限制：Development 描述文件只有 7 天有效期（当前 profile 到 2026-12-25），到期后 App 会打不开，必须重新签名重装。
- macOS 的自动更新不受影响，仍是下载 DMG 后由更新助手替换 `/Applications`。
- iOS 仍按版本打 ipa 上传，供手动安装（数据线 / Xcode `devicectl` / Finder / AltStore）：`python3 scripts/build_ios_native.py --ipa`，`scripts/publish_ios_native.py` 同时刷新服务器上的 ipa 与 `native-ios.json`/`native-ios.plist`（App 已不再读取，保留只为以后需要时可直接复用）。AltStore / SideStore 这类在机重签的方式同样受 7 天限制，但不用电脑。
- bundle 标识仍是 `com.chenshengquan.zhenhaokan.RJ8PT64JWW`（`ios_native/project.yml`），手动覆盖安装要一致，否则会变成第二个 App。

## 功能

- **发现**：左上角「真好看」切换频道，右边搜索。红果频道是「全屏大图 + 推荐 / 漫剧 / AI 剧」，其他频道是「大图 + 海报列表」，带分类、翻页和下拉刷新。红果推荐按书城顺序翻页，漫剧和 AI 剧走分类页。轻点海报播放或续播，长按弹片源菜单。
- **大图静音预览**（设置 › 发现）：打开后，顶部这张大图会自动播放一段**静音**的预览画面——取该剧的续播集（没有记录就第 1 集），循环播放，只有当前显示的那一张会播，离开发现页或切到别的剧就停。所有频道都生效：其他站源直接播；红果的 CENC 加密视频会先经 FFmpegKit 解密再播。低电量模式下跳过，失败原因写在 `Documents/player.log`。默认关闭。
- **频道解锁**：默认只显示红果，密码 `0415`，只对本次打开有效。iOS 长按标签栏 3 秒；macOS 长按左上角「真好看」3 秒、菜单栏「频道 › 解锁其他频道…」（`⇧⌘U`）或设置里的入口。解锁前单击「真好看」会提示解锁方式。
- **我的**：「历史 / 收藏 / 点赞 / 预约」四态 + 继续观看；历史合并本机记录与红果云端记录，云端列表需要登录；未解锁时只显示红果内容。
- **下载**：详情页选集入队，下载中 / 已完成、暂停 / 继续 / 删除、空间统计、已完成离线播放；未解锁时同样只显示红果。
- **播放**：AVPlayer + 自定义控件，选集、倍速、画面比例与画面调整、弹幕、上下集、进度记忆、画中画（iOS）、后台音频。播放期间屏幕常亮（暂停、播完或关闭播放器交还系统锁屏）；iOS 回前台时若画中画浮窗还开着会自动停掉、画面回主屏续播，不停在占位页。画面调整在播放器「⋯ › 画面设置」或底部「画面」按钮打开：视频底部浮出一条窄横条，标头右侧是画面比例「适应 / 填充」，下面一行是「清晰度」（自动 / 1080P / 720P / 480P），再下面是七项参数（亮度、饱和度、对比度、锐化、色调、色温、暗角），横向拖动即时生效，横条不遮画面中部；画面变化走播放器逐帧滤镜（`AVVideoComposition` + Core Image），拖动只改当前值、松手才存设置。弹幕画在最上层（控制条、渐变和调节条都不压暗它），纯白填充、按显示尺寸栅格化并带一层后方柔化阴影。红果选集在有多季时显示第一季、第二季，点一季会换到那一季的第 1 集；打开了自动下一集时，这一季的最后一集播完会进入下一季。季列表单独请求，失败或空包只让选集里不显示季，不换播放设备，也不在取流时一起发。弹幕只有红果有：其他站源没有弹幕接口，点「弹幕」会提示「当前片源没有弹幕，红果才有」；红果取弹幕失败时按钮同样不会亮起。弹幕画在控制层之上，不会被顶部渐变压暗，并按 30 秒一窗拉取，热门剧一集有几十到上百条，冷门剧可能一条都没有。播放开始约 2 秒后预取下一集，切集和连播更快。红果的 CENC 视频先用 FFmpegKit 解到缓存再交给 AVPlayer，首次播放有短暂准备。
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

- 播放主链路是 mobileV5：先注册独立设备，再请求 `https://api5-normal-sinfonlinea.fqnovel.com/novel/player/multi_video_model/player/v1`，query 用 `74332` / `7.4.3.32` / `channel=update_64` / `pv_player=74332`，必须保留 `X-Helios` 与 `X-Medusa`（缺任一个服务端返回 200 空正文）；空包再试 `sinfonlineb/player/v1` 与 preload。`mixed_video_id_map` 的键普通短剧是 `1004`，合集里的单条 PUGC 视频是 `1001`，键不对服务端同样回空正文。
- 目录、详情、搜索仍用 `73932` / `7.3.9.32` / `xiaomi_8662_64` 那套签名；红果搜索是 `GET /reading/bookapi/search/tab/v/`，剧集 tab `tab_type=29` 与短剧/综合 tab `tab_type=11` 各取一次合并——合集类内容（`content_type=1003`）只出现在 tab 11；联想接口里它们的 `word_type=album` 且没有 series_id，只能从 tab 结果拿。
- 合集（`content_type=1003`）：`video_detail` 只回全 0 集、没有分集列表，分集改从 `POST /novel/player/album_detail/v1/`（`album_id` + `need_video_detail_info`）拿；每一集是单条 PUGC 视频（`content_type=1001`），用它自己的 `series_id` 播放。
- 播放稳健性（对应 MyDouyin 的强项）：内容类型在搜索 tab、`video_detail`、`album_detail` 阶段记录，播放按记录先用对的 `mixed_video_id_map` 键（1001/1004），没记录才 1004 在前试错；mobileV5 四个端点（v5-a/v5-b/preload×2）与三条 73932 legacy 端点记录空包/报错冷却（空包 30 秒、报错 5 秒），播放时健康端点排前；端点都只回 bytevc2 时按 OS 播放器兼容参数（device_level=0、use_os_player）再请求一次，并用模型自带 `fallback_api` 带 `codec_type=3` 协商 bytevc1/HEVC。
- 远程播放参数 `hg-playback.json`（version_code/version_name/device_level）：第一次播放时从 `https://us.csqapp.xyz/zhenhaokan/hg-playback.json` 后台拉取（`HG_PLAYBACK_CONFIG_URL` 可覆盖），拉不到用内置默认值；源文件是 `scripts/hg-playback.json`，改它上传即可调参数，不用发版。
- 官网只在 `publicVideoSeo` 对上当前集时使用该集自己的公开地址，否则保持失败。
- 官方接口受风控影响，取流失败时 App 会显示重试和换源，不伪造成功。

## 验证状态（开发快照）
- 2026-12-21 构建号 macOS 77 / iOS 49：画面横条补回画面比例与清晰度——上一轮把画面设置改窄横条时漏掉了这两个入口，`setAspect` / `setQuality` 一度在整个 UI 里没有调用者。现在横条标头右侧是「适应 / 填充」分段，下面一行是「清晰度」（自动 / 当前可用的 1080P / 720P / 480P），再下面是七项参数。发版前先遇上签名证书问题：本机 8 张同名 Apple Development 证书被吊销，唯一未被本地标记的那张 `4AC4B1FE…`（序列号 `5F1D73CC…`）也被 Xcode 判为 revoked，且 Xcode 没有登录的 Apple ID 账号（构建报 `No Accounts`）；在 Xcode 重新登录并新建证书 `1CDE731F…`（2026-12-21 签发）后恢复。另外清理过 `derivedData`：证书吊销期间留下的半签名产物会让后续签名报 `errSecInternalComponent` / `invalid or unsupported format for signature`，删缓存重编即可。mac 77 DMG 与 iOS 49 ipa＋清单已上传（回读 77/49），macOS 77 装入本机 /Applications 并启动正常；新 ipa 用新证书签名、描述文件到 2026-12-28、手机在设备名单里（开发签名，仅数据线 / AltStore 安装）。画面比例、清晰度与横条观感待用户对照确认。
- 2026-12-21 构建号 macOS 76 / iOS 48：修 iOS 全屏后上下总觉得偏暗——`fillLayout` 的上下黑渐变原来只在 macOS 上跟随控制条淡出（`.opacity(controlsVisible)` 写在了 `#if os(macOS)` 里），iOS 全屏时控制条 4 秒自动隐藏后渐变仍一直盖着画面；现在两个平台都跟随控制条淡出，并把 iOS 强度从顶 0.78 / 底 0.9 调轻到顶 0.62 / 底 0.78（mac 仍是 0.42 / 0.55）。macOS 76 DMG 与 iOS 48 ipa 已上传（回读 76/48），macOS 76 装入本机 /Applications 并启动正常。iOS 全屏观感待真机对照确认（iOS 已关闭 App 内推送，ipa 需手动安装）。
- 2026-12-21 构建号 macOS 75 / iOS 47：修「画面调节没有任何效果」——`AVPlayerLayer.filters` 在播放器直通渲染路径上不生效，改走 `AVVideoComposition` 逐帧 Core Image 滤镜：每个 item 挂一份 composition，滤镜当前值放在 `PictureFilterBox` 里，拖动只改数值、松手才落盘，滑杆拖动同步写回绑定所以画面实时变。用真实解码帧（AVAssetReader 逐帧取像素）验证：亮度 100%/0%、色调、色温、暗角都确实改变了画面，全中性保持原样。修「弹幕被压暗」——上一轮把画面调节条抬到视频层之上时压低了弹幕的 zIndex，弹幕被视频和控制条盖住；现在弹幕固定画在最上层（zIndex 100），控制条、上下渐变、调节条都不再影响它的亮度，并给纯白字形加了后方柔化阴影（白字填充仍是 100% 白）。修「iOS 推送更新装不上」——iOS 关闭 App 内更新：不请求清单、不打开 itms-services，设置只显示当前版本；macOS 自动更新不变。mac 75 DMG 与 iOS 47 ipa 已上传（回读 75/47），macOS 75 装入本机 /Applications 并启动正常；画面调节实际观感与弹幕白度待用户对照确认。
- 2026-12-21 构建号 macOS 74 / iOS 46：修复 macOS 73 播放即闪退——两份系统报告都定位为 `CITemperatureAndTint` 的 `inputNeutral` 类型不匹配（该键要求 `CIVector` 白点，73 里传了 `CIColor`），现在用 `neutral`/`targetNeutral` 两个 `CIVector` 设置并把色温夹在 1000–20000K；用同一份滤镜构造代码跑 Core Image 校验，全中性/偏暖/偏冷/全开/全关五组滤镜链都出图无异常。画面调整重做为视频底部上沿的窄横条：七项参数一个横条切换，指哪拖哪、实时改画面，松手才写设置，横条打开时播放器手势层停用且控制层让开，不再挡住要看的中部画面。弹幕去掉最近邻缩放（改线性过滤＋边缘抗锯齿），按显示尺寸直接栅格化并开启字体平滑，按字形边界居中，字号 22→24，颜色保持纯白。mac 74 DMG 与 iOS 46 ipa＋清单已上传（回读 74/46），macOS 74 装入本机 /Applications 并启动无崩溃；用户画面上拖动、弹幕白度与滤镜观感待实机对照确认。
- 2026-12-21 构建号 macOS 72 / iOS 44：画面滑杆改 `AdjustmentSliderRow`——拖动期间的手套值在行视图本地 `@State`，`onChange` 逐次提交到设置；observable 链上的重渲染不再打断 Slider 手势（修「滑杆没法拖动」）。弹幕去掉黑描边（`inkColor` 与四向偏移循环删除），纯白填充最白最亮。mac 72 DMG 与 iOS 44 ipa＋清单已上传（回读 72/44），模拟器编译走通，mac 72 装入 /Applications。拖动与字幕白亮度待用户对照确认。
- 2026-12-21 构建号 macOS 71 / iOS 43：画面调整——屏幕亮度控制取消（`setBrightness`/`saveOriginalBrightness`/`MacScreenBrightness` 与折叠布局的亮度 gauges 全删），画面设置改四个滑杆：画面亮度/饱和度/对比度/锐化（CIColorControls 的 brightness/saturation/contrast ＋ CISharpenLuminance，中性点 50%，全中性跳过滤镜链），设置持久化在 AppSettings；弹幕描边改 80% 黑、白字更白。mac 71 DMG 与 iOS 43 ipa＋清单已上传（回读 71/43），模拟器编译走通，mac 71 装入 /Applications。候选未加：色调（CIHueAdjust）、暗角（CIVignette）、色温——要再说一声。
- 2026-12-21 构建号 macOS 70 / iOS 42：Mac 屏幕亮度滑杆复活——`setBrightness`/`saveOriginalBrightness` 补 Mac 分支；NSScreen 无公开亮度属性、macOS 27 上 `_CBBrightnessController` 私有类也探测不到（dlopen＋objc 类表都空），故滑杆在 Mac 上退到画面亮度（CIColorControls 滤镜），私有控制器将来可用时自动走屏幕背光。iOS 42 ipa＋清单、mac 70 DMG 已上传（回读 42/70），模拟器编译走通，mac 70 装入 /Applications。「画面亮度滤镜在 macOS 的 AVPlayerLayer 上是否生效」待用户滑一下确认；不生效则下一轮把滤镜挂到宿主图层。
- 2026-12-21 构建号 iOS 41 / macOS 69：iOS 播放屏幕常亮——`PlayerModel.updateIdleTimer` 让 `isIdleTimerDisabled` 跟随播放状态与意图（playing/buffering/wantsPlayback），暂停、播完、关闭交还系统锁屏，挂在 timeControlStatus 观察器、startPlayback、togglePlayPause、回前台四处；回前台若画中画浮窗还活着 `pip.stop()` 停掉、画面回主屏续播（此前停在「此视频正以画中画播放」占位页）。macOS 69 DMG 与 iOS 41 ipa＋OTA 清单已上传（回读 69/41），模拟器编译走通，macOS 69 装入本机 /Applications。在机 39/40 若无 OTA 入口需手动装一次 41；常亮与回前台续播待真机对照确认。
- 2026-12-21 构建号 iOS 40 / macOS 68：iOS bundle 统一为在机标识 `com.chenshengquan.zhenhaokan.RJ8PT64JWW`（project.yml，publish 脚本从那里读），itms-services 才能原地升级；`zhenhaokan-native-1.5.3+40-ios.ipa` 与 `native-ios.plist`/`native-ios.json` 已上传（线上回读 bundle-identifier/bundle-version 40 正确），macOS 1.5.3+68 DMG 已上传（回读 68）；iOS 模拟器编译走通。在机 39 早于 OTA 入口代码，需手动装一次 40，之后 41 起 App 内点更新。OTA 系统安装页待真机点一次确认。
- 2026-12-21 iOS itms-services OTA 更新：`UpdateService` 平台中立化（iOS 读 `native-ios.json`、手动检查时打开 itms-services manifest、启动静默检查、构建号更大时设置显示「发现新版本」）；设置「更新」区双平台共用（新增 `upToDate` 状态与新版角标）；新增 `scripts/publish_ios_native.py` 生成并上传 `native-ios.plist`（OTA manifest）与 `native-ios.json`，回读核对构建号与 sha256；1.5.3+39 的 ipa 与两份清单已上传（线上确认 build 39）。macOS 与 iOS 模拟器编译走通；OTA 的系统安装那一步待真机点一次确认（39 首装仍手动）。
- 2026-12-21 iOS 1.5.3+39 ipa 打包：`dist/ios-native/zhenhaokan-native-1.5.3+39-ios.ipa`（23622187 字节，SHA256 `1a3e2950bdf8bbddc5c6089c74f3c3b19be1beb5b3543d354dc68f24ce603c64`，已记入 SHA256SUMS.txt）。真机构建（generic 目的地＋自动签名）；Payload / codesign 深校验 / arm64 / 55 个框架条目 / `UIBackgroundModes audio` 校验通过；真机安装未做。
- 2026-12-20 macOS 构建号 67 已上传更新服务器并装入本机 `/Applications`，iOS 同步构建号 39（模拟器编译走通）：修 iOS 后台播放切回 App 停着等手动点播放——回前台切音频会话造成的 AVPlayer 瞬间 `.paused` 不再清播放意图，有意图直接续播（`PlayerModel` 的 `.paused` 分支前置续播判断）。并含 66 的全屏黑屏/Esc 错乱修复与弹幕间距、播放稳健性改动。线上清单回读为 1.5.3 构建号 67。回前台续播与全屏两项都待用户在亮屏会话里对照确认。
- 2026-12-20 macOS 构建号 66 已上传更新服务器并装入本机 `/Applications`，iOS 同步构建号 38（模拟器编译走通）：修 mac/iOS 全屏播放黑屏与全屏 Esc 返回后布局错乱——全屏切换后对内容树强制重排（mac 在窗口进出全屏通知里 `layoutSubtreeIfNeeded`，iOS 旋转后 0.05s/0.4s 两次强制重排），退出全屏后窗口 contentView 按 `contentLayoutRect` 完整复位（原来只修 x 原点）；player.log 增加全屏切换日志留证。并含 65 的弹幕间距收紧与播放稳健性改动。线上清单回读为 1.5.3 构建号 66，DMG `zhenhaokan-native-1.5.3+66-macos-arm64.dmg`，53017828 字节，SHA256 `63dcc0df740b748d5fefd36255a25eab1edfe9cc420e755e48aa9163e48d68e3`。全屏黑屏与 Esc 错乱待用户在已解锁屏幕上对照确认。
- 2026-12-20 版本 1.5.3：macOS 构建号 65 已上传更新服务器，iOS 同步 1.5.3 构建号 37（iOS 模拟器编译走通，ipa 与真机安装本轮未做）。弹幕间距收紧——泳道高 46→34（行间可见间距约 19pt→7pt）、水平间隔 40→24（含栅格边距后视觉间距约 54pt→38pt）、弹幕区高度占比 20%→25% 让小窗也能排满 3 泳道；并包含上一条的播放稳健性改动（内容类型首键、端点健康冷却、bytevc2 编码协商、远程播放参数）。线上清单回读为 1.5.3 构建号 65，DMG `zhenhaokan-native-1.5.3+65-macos-arm64.dmg`，53016558 字节，SHA256 `d10ae122fba8f3a385928649deda1fa9461b341d9995c9d6b79ebcc885c93d5f`。
- 2026-12-20 开发快照：红果播放稳健性（移植 MyDouyin 强项）——内容类型在搜索 tab、`video_detail`、`album_detail` 阶段记录，播放按记录先用对的 `mixed_video_id_map` 键（合集分集不再浪费一次 1004 空包）；mobileV5 四端点与三条 legacy 端点记空包 30 秒/报错 5 秒冷却做健康排序；bytevc2 全不可解时按 OS 播放器兼容参数重请求并用 `fallback_api`（codec_type=3）协商；远程播放参数 `hg-playback.json`（源文件 `scripts/hg-playback.json`，已上传 us.csqapp.xyz）第一次播放时后台拉取。新增 `provider_hongguo_playback_test` 8 项单测（键排序/健康排序/冷却记录/参数回退/编码选择/搜索内容类型/fallback_api 域名/模型解析），探针测试补内容类型断言。Go 全部测试通过，macOS 与 iOS 模拟器编译走通；已随 1.5.3+65 发版。
- 2026-12-20 版本 1.5.2：macOS 构建号 64 已上传更新服务器，iOS 同步 1.5.2 构建号 36（iOS 模拟器编译走通，ipa 与真机安装本轮未做）。内容为红果合集类短剧搜索与播放（下一条）。线上清单回读为 1.5.2 构建号 64，DMG `zhenhaokan-native-1.5.2+64-macos-arm64.dmg`，52991908 字节，SHA256 `66ad97483cb3a7dcf4b9f436b0310ac00bce2e86b895d72cdd23e6c610dc503d`；源码镜像推送 GitHub。另含 12-18 的收尾检查改造（`finish_task.py` / `sync_source.py` 校验必要文件与残留产物，不再生成镜像目录与源码包）。
- 2026-12-20 macOS 1.5.1 构建号 63 已上传更新服务器：红果合集类短剧搜索与播放——《我的妹妹不可爱》等合集剧（`content_type=1003`）现在能搜到，选集与播放可用；搜索合并剧集 tab 与短剧/综合 tab 的结果。线上清单回读为 1.5.1 构建号 63，DMG `zhenhaokan-native-1.5.1+63-macos-arm64.dmg`，52991900 字节，SHA256 `820186124eb7e33a8f976be071af2d99efc21ac1680aa48a8a5e04e19a7eaab6`。
- 2026-12-20 开发快照：红果合集类短剧的搜索与播放。《我的妹妹不可爱》是合集（`content_type=1003`），只出现在短剧/综合搜索 tab——搜索现在把剧集 tab（`tab_type=29`）与短剧 tab（`tab_type=11`）各取一次合并，集数与更新状态（「更新至 N 集」）从 `album_info` 补齐；合集详情改从 `album_detail` 取分集（`video_detail` 对合集只回全 0 集），每一集是单条 PUGC 视频（`content_type=1001`）用自己的 `series_id` 播放，`mixed_video_id_map` 键 1004/1001 都试。新增 `provider_hongguo_search_probe_test`：搜索命中合集、详情返回 5 集、合集分集播放（720P 明文）与普通短剧基线集（1080P CENC）取流成功。Go 全部测试通过，iOS 模拟器与 macOS 编译走通；应用内与真机的合集搜索、选集和播放效果待确认。
- 2026-12-18 合并为单一源码目录：删除了 `../guoapp` 镜像目录与 `真果·鉴-*.zip` 归档，收尾脚本 `finish_task.py` 与 `sync_source.py` 改为校验必要文件齐备、源码树内无残留构建产物（构建缓存与产物只放 `.work/` 和 `dist/`），`//go:embed` 源码资产 `native/core/hongguo_f13_blob.gz` 列入白名单；AGENTS.md 同步更新。两条校验命令均通过（360 个文件）。
- 2026-12-18 iOS 1.5.1 构建号 35：修 34 的闪退回归。崩溃日志 `ZhenHaokan-2026-12-18-100701.ips` 显示 `EXC_BREAKPOINT`，栈为 `publishArtwork` 的闭包 → `MPMediaItemArtwork jpegDataWithSize:` → `_dispatch_assert_queue_fail`：`MPMediaItemArtwork` 的取图回调由 MediaPlayer 在后台队列调用，闭包继承了 MainActor 隔离，运行时隔离断言失败。修复为 `nonisolated static` 函数内创建 `@Sendable` 回调并以 `@unchecked Sendable` 承载图片；`MPRemoteCommandCenter` 各命令回调同样标注 `@Sendable`。iOS 编译通过并已安装 1.5.1+35。取崩溃日志用 `devicectl device copy from --domain-type systemCrashLogs`。播放与锁屏效果待真机确认。
- 2026-12-18 iOS 1.5.1 构建号 34：修锁屏后台换集暂停与锁屏无播放信息两个问题。取流超时看门狗改为后台限次重试（每 15 秒一次、最多 6 次，日志记 `background stall retry` / `load timeout`），不再在后台直接 `pause` 并清掉播放意图；新增 `MPNowPlayingInfoCenter`（标题、集数、画质、时长、封面、播放速率、播放状态）与 `MPRemoteCommandCenter`（播放、暂停、上一集、下一集、拖动进度），关闭播放器时清空锁屏信息。iOS 模拟器与真机构建、macOS 编译均通过；真机已安装 1.5.1+34，描述文件签名有效（2026-12-25 到期）；+34 ipa 校验通过（仅 Payload / codesign 深校验 ok / arm64 / 8 框架 / UIBackgroundModes audio）。锁屏长连播效果待真机确认。
- 2026-12-18 描述文件已恢复：Xcode 重新登录账号后自动签名生成有效描述文件（免费账号有效期至 2026-12-25），`verify_device_app` 校验证书签名、包标识与有效期通过；真机免费账号限 3 个 App，手机已有 JSCPA / 真好看 / 夏祭，故用已安装标识 `com.chenshengquan.zhenhaokan.RJ8PT64JWW` 原地升级安装到 1.5.1+33，安装并启动成功；发布 ipa 仍为标识 `com.chenshengquan.zhenhaokan`，校验通过（仅 Payload / codesign 深校验 ok / arm64 / 8 框架）。后台换集时画中画是否持续显示仍待真机确认。
- 2026-12-18 描述文件失效导致的真机安装阻塞：本机磁盘上的 `iOS Team Provisioning Profile: com.chenshengquan.zhenhaokan` 的 CMS 签名已被历史上延长日期的逻辑破坏（原始描述文件有效期至 2026-12-14，被改成 2027-01-13），设备校验返回 0xe8008009；本机其余描述文件均已过期，Xcode 未登录 Apple ID 账号因此无法自动签名或重新下载。打包脚本 `verify_device_app` 现会校验描述文件 CMS 签名、包标识与有效期，遇到无效描述文件直接失败；iOS 1.5.1+33 产物因描述文件无效暂未留在 `dist/`，待账号恢复后重新签名打包。macOS 1.5.1+62 不受影响，已发布。

- 2026-12-18 macOS 1.5.1 构建号 62、iOS 构建号 33：后台自动换集期间保留后台执行任务与 handoff 标记，直到新 item 真正进入 playing 或 8 秒超时；旧集结束通知在 loading/ended 状态被忽略，防止重复触发下一次切集；后台暂停自愈只在自动切集宽限期内触发。真机日志确认此前画中画消失属系统单独停止（`pip did stop`），播放器未关闭、音频未中断。双端编译及 native/core 全部 Go 测试通过；线上清单回读为 1.5.1 构建号 62；+33 ipa 校验通过（仅 Payload / codesign 深校验 ok / arm64 / 8 框架）。锁屏连播的画中画持续显示效果待真机验收。

- 2026-12-18 开发快照：后台自动下一集切换期间保留后台执行任务和 handoff 标记，直到新 item 真正进入 playing 或 8 秒超时；旧集结束通知在 loading/ended 状态被忽略，防重复触发下一次切集；后台暂停自愈只在自动切集宽限期、播放速率为 0 且新 item 位于开头时触发。双端编译及 native/core 全部 Go 测试通过；手机当前锁定，画中画小窗关闭原因与本次修复效果尚未真机验收。

- 2026-12-15 开发快照：弹幕、下一集预加载与普通读取使用独立会话；正常取消不再显示弹幕失败提示。用 Swift 生成的会话标识验证 Go 并发读取和同类取消，弹幕相关测试、iOS 模拟器与 macOS 编译通过。首播慢网场景待真机验证。

- 2026-12-15 macOS 1.5.1 构建号 60、iOS 构建号 31：开发快照那批修复的正式版——后台自动换集只补播一次、过期播放项与备用线路回调不再覆盖当前集、集号不连续可连播、缓冲换画质不误判暂停、弹幕任务与缓存清理、历史进度按时间串行上报并重试、Mac 控制条隐藏时去掉全屏遮罩、iOS 监听系统音量、半折叠小窗可滚动、描述文件不再改日期改用自动签名。双端编译与进度队列模拟测试通过；线上清单回读为 1.5.1 构建号 60；+31 ipa 校验通过（仅 Payload / codesign 深校验 ok / arm64 / 8 框架）；锁屏、画中画、外设、折叠屏与云端行为仍待真机验收。

- 2026-12-15 开发快照：后台自动换集仅短时补播一次，过滤失效播放项及过期备用线路，处理非连续集号、缓冲换画质、超时与弹幕任务清理；同剧进度按时间串行上报并重试一次。Mac 隐藏控制条时去掉全屏遮罩，iOS 监听系统音量、半折叠小窗口可滚动。移除修改描述文件日期的逻辑，改用 Xcode 自动签名与产物标识，真机可用 ZHK_BUNDLE_ID 指定标识。双端编译及进度队列模拟测试通过；锁屏、画中画、外设、折叠屏、云端及真机签名未验收。

- 2026-12-15 开发快照：已撤回 iOS 30 的换集音频重激活、预加载切换后台任务及回前台扩大续播条件。真机 30 在 15:42 三次画中画启动后均连续重建两次控制器；现保留启动中或活动中的控制器与原视频层，停止或失败后再接入最新图层，忽略旧控制器回调。iOS 模拟器及 macOS 编译通过，小窗持续显示仍待真机验证。

- 2026-12-15 macOS 1.5.1 构建号 59、iOS 构建号 30：两条——① Mac 倍速胶囊的琥珀色来自根目录全局 `.tint(Palette.amber)`（macOS 的 Menu 吃 tint、plain Button 不吃），PlayerPillMenu 显式 `.tint(Palette.textPrimary)` 恢复成和选集/画面/弹幕同色；② iOS 后台连播补强三处：`handleEnded` 换集边界在后台重新 `setActive` 音频会话（防新旧 item 空隙掉会话）、`playPrepared` 补 background task hold（与 performLoad 的 preserveItem 对齐）、`.active` 回前台按 `wantsPlayback` 直接续播（覆盖锁屏暂停模型不知情的情形）；另按用户「切后台画面闪一下退掉、切回 App 仍正常播放」的描述给播放器视图加 appear/disappear 生命周期日志，下轮用 player.log 判定是视图真被重建还是视频层瞬时丢图。双端编译走通；线上清单回读为 1.5.1 构建号 59；+30 ipa 仍手动签名链路。
- 2026-12-15 macOS 1.5.1 构建号 58、iOS 构建号 29：两条——① Mac 功能条倍速胶囊旁多出一个折线指示按钮（Menu 自带的 disclosure indicator 在 macOS 上单独成键），PlayerPillMenu 补 `.menuIndicator(.hidden)` ＋ macOS `.menuStyle(.borderlessButton)`，与溢出菜单同款处理，只留「1.0x ⌄」单胶囊；② iOS 锁屏后台连播换集后会停：最可疑一环是 updateControlState 的 paused kick 分支只踢一次（backgroundResumeKick 到 .playing 才释放），换集边界两次 .paused 叠加时播放器就停在暂停；kick 条件改为 wantsPlayback＋后台＋playing/buffering/loading＋rate==0，每次 paused 都能重踢；另给 ended / startPlayback / paused / playback failure 四处诊断带 background / wantsPlayback / state / kick / attempts / rate 兜底。双端编译走通；线上清单回读为 1.5.1 构建号 58；+29 ipa 仍手动签名链路。
- 2026-12-15 macOS 1.5.1 构建号 57、iOS 构建号 28：四条——① 播放器顶栏返回键改上下文感知：全屏（Mac 全屏 / iOS 横屏）按它等同 Esc 只退出全屏继续播，窗口态照旧关闭播放器，与隐藏 Esc 按钮共用同一个 backAction；② Mac 全屏上下渐变减淡（顶 0.78→0.42、底 0.9→0.55，iOS 全屏保持原值），控制条可读性靠剩余渐变兜底；③ iOS 音量改控制系统音量：新增 SystemVolumeBridge / SystemVolumeHost（隐藏 MPVolumeView 取其 slider 写系统音量，带一次回读重试），player.volume 恒为 1，手势起始先回读系统当前音量与硬件音量键一致，HUD 与拖拽比例不变；macOS 保持 player.volume 原链路；④ iPhone Duo 半折叠排版重做：标题行（圆形返回键＋标题/集数＋画中画＋更多）移入下半控制区，视频区不再叠顶栏，中间一行是左右竖胶囊滑杆（屏幕亮度/系统音量，图标在上）＋居中 ±10 秒与播放暂停（TransportControls 新增 showsEpisodeSkip，半折叠隐藏上/下一集），带时间标签的进度条保留，参考图弹幕输入条的位置换成现有功能条（选集/倍速/画面/弹幕/全屏）。双端编译走通；线上清单回读为 1.5.1 构建号 57；+28 ipa 仍手动签名链路；devicectl 安装仍 4016（手机锁屏），由用户自装；半折叠排版与系统音量只有编译验证，待真机确认。
- 2026-12-15 macOS 1.5.1 构建号 56、iOS 构建号 27：修「第一次打开提示弹幕加载失败」——首条弹幕原来在 performLoad/playPrepared 换流后立即发起，那时新 item 的 duration 还没读到（为 0），durationMs 退化成 max(0, window+1)=1，红果对 playlet_item_duration=1 的请求给不出有效游标就报错；第二集起 duration 残留上一集的值反而「正常」，所以只有第一次打开弹错。现在：performLoad 换新集（position 参数 ≤1）时 position/duration 归零、playPrepared 同样归零（换集不再残留上一集的进度和时长，进度条与历史记录也不闪旧值）；loadDanmakuWindow 在 duration 未知时跳过请求并释放任务，由 0.25s 周期 tick 的 maybeLoadDanmaku 带真实 duration/position 重试（不消耗 2s 节流）。另修 loadDanmakuWindow 命中已缓存窗口时改为并回缓存弹幕再返回（原来空返回还留着已完成任务，30 秒窗口内关开弹幕会一直空到下个窗口）。双端编译走通；线上清单回读为 1.5.1 构建号 56；+27 ipa 仍手动签名链路；devicectl 安装仍 4016（手机锁屏），由用户自装；iOS 运行时只有编译验证。
- 2026-12-15 macOS 1.5.1 构建号 55、iOS 构建号 26：连播换集进度条复现的修正（54/25 的后续）——自动连播有两条路径：预加载就绪走 playPrepared 秒切，这条原来不隐藏控制条，且旧集播完时 timeControlStatus 会补发一个过期的 .paused，把刚置为 .buffering 的新集翻回 .paused，onChange→scheduleHide 命中 paused 分支就露出进度条；预加载没就绪走 loadEpisode，才有 25 的保护。前几集预加载跟不上走保护路径所以不弹，几集后预加载就绪就复现，与「刚开始不弹、没几集后又弹」一致。修正两处：playPrepared 换集即 controlsVisible=false；updateControlState 的 paused 翻转守卫补 state != .buffering，过期 paused 不再打断换集（用户暂停、失败、播完各自显式置状态，不受影响）。双端编译走通；线上清单回读为 1.5.1 构建号 55；+26 ipa 仍手动签名链路（xcodebuild 按名字匹配描述文件不认字节续期后的 CMS，与 +23 起的最终形态相同）；devicectl 安装仍 4016（手机锁屏），由用户自装；iOS 运行时行为只有编译验证。
- 2026-12-12 修复历史与搜索：播放写历史后没有通知界面，「我的」要等重启或手动刷新才出现新记录，现在写入后立即 touchLibrary；历史刷新原来还要等最多 30 条云端顺序回传，回传改到后台，刷新只等云端读回。非红果站源搜索原来给 modulecore 发不存在的 "search" 操作、一律报「不支持的应用操作」，现在复用 catalog 操作走各模块自己的 search：剧果、帝果、笔盒、潮流、短剧one、Hanime1、爱看机器人、MissAV 返回站点搜索结果，黄果视频、黄果旧站没有站点搜索、回退本地筛选并保留提示；新增 module_search_test 覆盖。Go 全部测试通过，iOS 模拟器与 macOS 编译走通，还没有在手机上对照历史和搜索。
- 2026-12-15 macOS 1.5.1 构建号 54、iOS 构建号 25：历史与沉浸式三条——「我的」每次打开 onAppear 强制 load（磁盘重读 + 云端 syncHistory 破 120s 节流），不再只在空列表时加载；performLoad 进入即 controlsVisible=false，scheduleHide 的非 playing 分支只对 paused/failed/ended 强制露出控制条，换集/开播不再先闪进度条；关闭播放器 close()→saveProgressNow 立即落盘 + reportProgress 上传（原有链路，配合 onAppear 强刷闭环）。线上清单回读为 1.5.1 构建号 54。+25 ipa 校验通过；devicectl 安装仍 4016（手机锁屏），由用户自装。
- 2026-12-14 macOS 1.5.1 构建号 53、iOS 构建号 24：搜索顶栏双平台统一——iOS 弃用 searchable，改用和 Mac 同款的视图内输入框＋搜索键（打开即聚焦；回车、点搜索键、隐藏默认按钮三路提交），修掉「键盘搜索键完全没反应」。线上清单回读为 1.5.1 构建号 53。+24 ipa 校验：版本/构建/arm64/8 框架/仅 Payload/codesign 深校验通过；devicectl 安装仍 4016（手机锁屏），由用户自装。
- 2026-12-14 真机安装受阻记录：iOS 搜索修复（44–49）手机上一直没拿到——iOS 无自动更新通道；重装时 free 描述文件当天 10:25 到期报 ApplicationVerificationFailed，且 Xcode 无登录账号无法续签，build_ios_native.py 增加 patch_free_profile：把 embedded.mobileprovision 的 ExpirationDate 原地续到 +30 天（日期串等长字节替换，CMS 结构不动），+23 ipa 与真机构建都带补丁后的描述文件。签名最终形态：Xcode 会验描述文件的 CMS 签名，字节续期的文件它不认，故 build_ios_native.py 真机构建改手动签名（CODE_SIGN_STYLE=Manual + 证书 SHA1 4AC4B1FE… + 描述文件名）绕开账号，嵌入续期描述文件后再整体 codesign 重签；+23 ipa SHA256 `c7c6da053f0593b06d72051502a126bc57fe457b674334265d006a3da5c203a3`。devicectl 安装仍停在 4016（手机锁屏），解锁后重试；长期解法是在 Xcode 账号里加回 Apple ID 让描述文件自动续签。
- 2026-12-14 macOS 1.5.1 构建号 52、iOS 构建号 23：Esc 上下文感知——返回键上的 cancelAction 摘掉，改为播放器根视图的隐藏取消按钮：全屏按 Esc 只退出全屏继续小窗播放，窗口态按 Esc 才关闭播放器回标签页；返回键点击行为不变。线上清单回读为 1.5.1 构建号 52。Esc 行为仍待用户更新后确认（焦点一直被抢没拍图）。
- 2026-12-14 macOS 1.5.1 构建号 51、iOS 构建号 22：全屏黑边二次修正——50 的上下留边在 16:9 屏上挤出左右黑边（四边都有），用户拍图否掉；16:9 屏＋16:9 片源时「只有上下黑边」几何上等于留边 0，于是 51 去掉留边让视频全幅，改加重上下渐变（顶 0.78→clear@0.24、底 0.9）保证边缘字幕与控制条可读。线上清单回读为 1.5.1 构建号 51。效果仍待用户更新后拍图对照。
- 2026-12-14 macOS 1.5.1 构建号 50、iOS 构建号 21：播放器全屏恢复上下黑边——macOS 全屏时视频区上下留边（上 48 / 下 76），标题栏与控制条落在黑边上，不再压在亮画面上看不清；竖屏 iOS 不变。线上清单回读为 1.5.1 构建号 50。黑边效果没有在本机拍图确认（焦点一直被抢），留待用户更新后对照。
- 2026-12-14 macOS 1.5.1 构建号 47–49、iOS 构建号 18–20：搜索回车与空态的收尾修正。47：搜索框呈现后自动聚焦、同关键词重复提交去重；48：被取代或超时取消的 context canceled 不再当报错（按消息识别，此前只认 Swift CancellationError 没认出 FFI 回来的这条），无结果时自动重提一次并保持加载；49：回车等同搜索改为 sheet 内隐藏默认按钮接管 Return（与输入框焦点无关），修掉「回车只选中文字 / 回车不提交」。线上清单回读为 1.5.1 构建号 49，DMG `zhenhaokan-native-1.5.1+49-macos-arm64.dmg`，SHA256 见 `dist/macos-native/SHA256SUMS.txt`。回车链路仍只有编译验证：本机副屏、微信、WPS、游戏轮流抢焦点，没能在界面上拍图确认。
- 2026-12-14 macOS 1.5.1 构建号 46 已上传更新服务器：搜索 sheet 打开即聚焦搜索框，回车等同按下「搜索」键（之前 sheet 打开时焦点不在输入框，回车无处落）。线上清单回读为 1.5.1 构建号 46，DMG `zhenhaokan-native-1.5.1+46-macos-arm64.dmg`，52833265 字节，SHA256 `e2a6a2028758adb395f12090acf99b48d1b6cba1cf0ae0cd58c3a0bfe7bd757d`。
- 2026-12-14 macOS 1.5.1 构建号 45 已上传更新服务器：搜索空态门槛修正——「没有找到相关剧集」只在提交过当前关键词且无结果时出现；输入过程中不再先闪空态（非红果频道输入时改为什么都不显示，红果显示联想词），提交后加载期间显示加载图标，最近搜索只在空框时显示。线上清单回读为 1.5.1 构建号 45，DMG `zhenhaokan-native-1.5.1+45-macos-arm64.dmg`，52836221 字节，SHA256 `5da9c01ca85eb3f659827368b5da9cd471cedcae2429dce20b8f1b476fc5cbb9`。
- 2026-12-14 macOS 1.5.1 构建号 44 已上传更新服务器：Mac 搜索重做——sheet 内加视图顶栏（关闭键＋搜索键，Esc 关闭），搜索框回车或点「搜索」必提交（原来 macOS 上 `.searchable` 的回车不触发 submit，其他频道搜了也没反应）；提交前取消联想请求、联想只在无结果且未在加载时发、取消产生的 context canceled 不再当报错显示（红果搜索先报错再出结果、点推荐没反应或很慢都源于请求互取消）。线上清单回读为 1.5.1 构建号 44，DMG `zhenhaokan-native-1.5.1+44-macos-arm64.dmg`，52838451 字节，SHA256 `fd25422a51711c334d305024d02d32edbb5743abacacd8e825e036175560da2a`。打开搜索卡死一项没有在本机复现到（副屏和微信窗口抢焦点），关闭键与 Esc 已兜底。
- 2026-12-12 决定：Mac 音量保持系统音量键 / 菜单栏，App 内不加音量控件；上下滑手势与音量浮层为 iOS-only，macOS 43 相对 42 只多了启动时从设置恢复音量的共用管路（默认 1，与之前一致），没有用户可见变化，后续也不为 Mac 单独跟版发音量包。
- 2026-12-12 macOS 1.5.1 构建号 43 已上传更新服务器：播放器上下滑动调节音量（iOS 手势：竖滑改音量、屏幕居中浮层实时显示百分比、松手持久化到设置，静音时图标切 speaker.slash），与画面亮度、发现页下移同批源码。线上清单回读为 1.5.1 构建号 43，DMG `zhenhaokan-native-1.5.1+43-macos-arm64.dmg`，52811195 字节，SHA256 `0f088a7f86c8e1c77666f9adffabfa1f82262520c955c63f86f9564e59438f80`。手势只做了编译验证：本机 Xcode 没有 Simulator.app，模拟器无界面发不了触摸事件。
- 2026-12-12 macOS 1.5.1 构建号 42 已上传更新服务器：画面亮度可调（「画面」菜单新增画面亮度滑杆，CIColorControls 作用于视频层，默认 65% 即比中性偏亮，解决 Mac 上亮度无法调整、默认偏暗）；发现页横屏时信息区与右侧操作栏整体下移（heroOverlayInset 横屏 24、竖屏保持 108），缩小底部黑边。线上清单回读为 1.5.1 构建号 42，DMG `zhenhaokan-native-1.5.1+42-macos-arm64.dmg`，52723270 字节，SHA256 `4bee1917854b24f876c8c819e6a93dbed47008215177741d6d3ff4676d58316c`。这两项只做了编译验证：当时 Mac 处于锁屏，没能在界面上对照亮度和下移效果。
- 2026-12-12 macOS 1.5.1 构建号 41 已上传更新服务器：历史与搜索修复（见下条）。线上清单回读为 1.5.1 构建号 41，DMG `zhenhaokan-native-1.5.1+41-macos-arm64.dmg`，52753227 字节，SHA256 `3fd6f6dca4d11729cd0beb77ce38a48565bb2f206f4e30ad16b20c64d3c0d24c`。还没有在 Mac 上对照历史和搜索，也没有走过这次自动更新。
- 2026-12-14 iOS 显示版本 1.5.1、构建号 20，打了 ipa：`dist/ios-native/zhenhaokan-native-1.5.1+20-ios.ipa`（含搜索回车、空态门槛、自动重提修正）。校验：解包后顶层只有 `Payload`、`codesign --verify --deep --strict` 通过、arm64、内嵌 8 个 FFmpegKit 框架。没有装到手机上对照，也没有上传到任何服务器；iOS 没有自动更新通道，这个 ipa 只是本地产物。
- 2026-12-12 macOS 1.5.1 构建号 40 已上传更新服务器。构建号 35、38 改的是边距和播放层，没抓到原因：退出全屏后再全屏，窗口内容视图会在尺寸稳定前被撑大（本机实测 2820×1508 对 1920×1080），旧判断只在“内容偏小或 x 偏移”时纠正，过大的内容留下，16:9 画面按这个过大的宽度居中，于是左边留黑边、整体右移、右边被裁。现在全屏时内容视图按 frameView 四个边都对齐，过大和偏移都会纠正；播放层加铺满时同样按四个边判断。本机 Debug 版按同一套源码跑「全屏→退出→再全屏」，内容视图稳定在 1920×1080 与 frameView 一致，重进的画面满屏、控制条居中，对照截图确认不再偏移。线上清单回读为 1.5.1 构建号 40，DMG `zhenhaokan-native-1.5.1+40-macos-arm64.dmg`，52705445 字节，SHA256 `5c41a448ec5d6de46aa4de1bb98b19f9fe437659318681ee2f1794bbf5e97a2f`。这一版还没有走过自动更新，也没有在真机 Mac 上按用户路径手动全屏对照。iOS 仍是 1.5.0，构建号 10。没有推到 GitHub。
- 2026-12-12 修复 Go 核心的目录分页与播放列表 bug：红果每个 feed 一次目录调用只推进一页，不再跨 feed 共享游标或把已存会话反复复用；总目录不再混入推荐 feed，头部刷新无新内容时保留原续读游标；黄果 AI 站总目录只取 AI 短剧主分类；HLS 播放列表对无扩展名的 octet-stream 响应按 #EXTM3U 内容识别。Go 全部单元测试通过，iOS 模拟器与 macOS 编译走通，还没有在设备或 Mac 上对照这几条链路。
- 2026-12-12 macOS 1.5.1 构建号 39 已上传更新服务器。构建号 38 一打开播放就闪退：收起侧栏时改分割线又触发同一次收起，调用栈叠满。现在收起过程中不再跟着这次尺寸变化再收一次。线上清单回读为 1.5.1 构建号 39，DMG `zhenhaokan-native-1.5.1+39-macos-arm64.dmg`，52704534 字节，SHA256 `047971a7cde90bdda9bab222b564dc009e8ed33572ec4757d601e8e1e2b543e0`。崩溃记录来自本机 13:53 的构建号 38。还没有在 Mac 上打开播放对照这一版，也没有走过这次自动更新。iOS 仍是 1.5.0，构建号 10。没有推到 GitHub。
- 2026-12-12 macOS 1.5.1 构建号 38 已上传更新服务器。全屏退出后再进入全屏时，窗口内容边距要等全屏状态稳定后再改，播放层按视图左上角重新铺满，画面不再整体偏右。线上清单回读为 1.5.1 构建号 38，DMG `zhenhaokan-native-1.5.1+38-macos-arm64.dmg`，52752919 字节，SHA256 `aac8adcf38a710a65549906b3e7b547621ce3b8e00084c8b521c166e841c64f3`。还没有在 Mac 上对照这次全屏，也没有走过这次自动更新。iOS 仍是 1.5.0，构建号 10。没有推到 GitHub。
- 2026-12-12 macOS 1.5.1 构建号 37 已上传更新服务器。播放页自动收起发现、我的、下载侧栏，退出播放后按原来的展开状态恢复。全屏进出时如果选中项被带到「我的」，会改回正在播的那一页，不退出播放。线上清单回读为 1.5.1 构建号 37，DMG `zhenhaokan-native-1.5.1+37-macos-arm64.dmg`，52742286 字节，SHA256 `8181f3ef600d57b7c4580e2004c55fc0c424c5906690a4e3a8268c868a2758a1`。还没有在 Mac 上对照侧栏和退出全屏，也没有走过这次自动更新。iOS 仍是 1.5.0，构建号 10。没有推到 GitHub。
- 2026-12-12 macOS 1.5.1 构建号 36 已上传更新服务器。弹幕先按屏幕像素画成位图再平移，避免滚动时把字重新采样发糊。发现页下拉刷新接着取还没出现过的推荐，不再每次回到同一批。线上清单回读为 1.5.1 构建号 36，DMG `zhenhaokan-native-1.5.1+36-macos-arm64.dmg`，52630062 字节，SHA256 `f39021cc67bd34b73386f651d3e4a36d1cc105f6d912188886843876546d5878`。还没有在 Mac 上对照弹幕和发现页，也没有走过这次自动更新。iOS 仍是 1.5.0，构建号 10。没有推到 GitHub。
- 2026-12-12 macOS 1.5.1 构建号 35 已上传更新服务器。全屏时画面不再因为安全区被多算一次而左移，播放层在窗口完成全屏或改变大小后重新铺满。线上清单回读为 1.5.1 构建号 35，DMG `zhenhaokan-native-1.5.1+35-macos-arm64.dmg`，52624558 字节，SHA256 `418ccb7f2cc003fce0264db9b9dfd5f59e2c757cbda40eb7511ef567e8a5d21e`。还没有在 Mac 上对照这次全屏，也没有走过这次自动更新。iOS 仍是 1.5.0，构建号 10。没有推到 GitHub。
- 2026-12-12 macOS 1.5.1 构建号 34 已上传更新服务器。弹幕穿过一屏的时间从 8 秒改为 12 秒。线上清单回读为 1.5.1 构建号 34，DMG `zhenhaokan-native-1.5.1+34-macos-arm64.dmg`，52725218 字节，SHA256 `cf80f2bbb903b5dd5f7880c16ca105ead3a86bf4e7ed8e3e802869c8beb6374c`。还没有在 Mac 上对照滚动速度，也没有走过这次自动更新。iOS 仍是 1.5.0，构建号 10。没有推到 GitHub。
- 2026-12-12 macOS 1.5.1 构建号 33 已上传更新服务器。点「真好看」不再弹出解锁提示，长按 3 秒仍可输入密码。弹幕字号改为 22，描边减细，并按屏幕倍数绘制；最多 3 行，同时仍不超过画面高度的 20%。线上清单回读为 1.5.1 构建号 33，DMG `zhenhaokan-native-1.5.1+33-macos-arm64.dmg`，52725212 字节，SHA256 `de70f242a6c96c3a6c8bd551693d0c4571398977b1b99560912b952cae3d78ce`。还没有在 Mac 上对照点击提示和弹幕，也没有走过这次自动更新。iOS 仍是 1.5.0，构建号 10。没有推到 GitHub。
- 2026-12-12 macOS 1.5.1 构建号 32 已上传更新服务器。弹幕固定在画面上方，行高合计不超过画面高度的 20%，并按播放时间连续滚动。空格暂停或继续，左右方向键各跳 10 秒。线上清单回读为 1.5.1 构建号 32，DMG `zhenhaokan-native-1.5.1+32-macos-arm64.dmg`，52726654 字节，SHA256 `de99a626be89a33847d9d9d7bc95868edbc2958646fc280b2e2587062e277803`。还没有在 Mac 上对照弹幕和按键，也没有走过这次自动更新。iOS 仍是 1.5.0，构建号 10。没有推到 GitHub。

- iOS：模拟器已走通发现、详情、我的、下载、播放（解密后画面正常）、全屏、搜索、二维码登录；真机 iPhone Duo 已安装并对照外屏单栏、内屏分栏、播放和横屏全屏。
- macOS：已走通发现页、各频道目录、播放取流与画面渲染、窗口内播放页与返回、自动更新（构建号 8 → 9 从线上清单下载、校验、替换、重开）。
- 未验证：macOS 的画中画与 AirPlay（未实现）、青空账号登录、iPhone Duo 部分折叠姿态、连续播完多集。
- 2026-12-09 界面改动是开发快照，只做了编译检查，还没有在手机和 Mac 上对照：我的页下拉刷新和删除后立刻更新、发现页更多按钮去掉系统箭头、播放菜单去掉切换片源、Mac 全屏隐藏标题和折叠按钮、大图静音预览开关立即生效、手机横竖切换时发现页按当前宽度重排且标签留在底部。
- 2026-12-09 后台连播是开发快照，只做了编译检查，还没有在手机上对照：自动下一集如果已经预取，会直接换上下一集继续播，不再先清空播放器；音频类别只设置一次。
- 2026-12-09 发现页大图在 Mac 上把介绍和播放、点赞、收藏下移并收掉底部黑边，分享已去掉，更多只留省略号。点赞若服务端已有记录（返回「重复操作」）按成功处理，打开发现页会按点赞列表点亮红心。iPhone Duo 半折叠时播放页上半放画面、折痕下半放进度和播放控制。界面和半折叠是开发快照：只做了编译检查，半折叠没有在 iPhone Duo 上对照。点赞写入用本机账号对过一次未点赞的剧，成功后已取消。
- 2026-12-11 macOS 1.5.1 构建号 31 已上传更新服务器。播放视频时保持屏幕常亮：系统播放器在 Mac 上默认允许显示器休眠，播放器已改为播视频时阻止休眠，暂停后仍按系统设置休眠。线上清单回读为 1.5.1 构建号 31。还没有在 Mac 上等到该锁屏时对照，也没有走过这次自动更新。iOS 仍是 1.5.0，构建号 10。没有推到 GitHub。
- 2026-12-11 macOS 显示版本改为 1.5.1，构建号 30，已上传更新服务器。播放时标题旁的侧栏可以展开发现、我的、下载；选集标题旁有收藏和收起。线上清单回读为 1.5.1 构建号 30。还没有在 Mac 上点过侧栏和收藏，也没有走过这次自动更新。iOS 源码仍是 1.5.0，构建号 10，安装包没有按 1.5.1 重打。没有推到 GitHub。
- 解密缓存最多保留 6 个文件，空间不足时按最近使用清理。

## 许可

本项目以 GPL-3.0 发布。站源模块来自 [guoapp-modules](https://github.com/guoapp-modules)（GPL-3.0），FFmpegKit 为 GPL 构建，仅用于设备端解密与转码。
