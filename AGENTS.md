# 真好看 开发约定

## 项目范围

本目录只维护「真好看」的原生 iOS 和 macOS 应用，站源请求、解析、播放和解密都在设备上完成：

| 目录 | 内容 |
| --- | --- |
| `ios_native/` | iOS / iPad / iPhone Duo 的 SwiftUI 应用（`ZhenHaokan`） |
| `macos_native/` | macOS 的 SwiftUI 应用（`ZhenHaokanMac`），和 iOS 共用 `ios_native/ZhenHaokan` 里的源码 |
| `native/` | Go 核心（`core`）、FFI 入口（`bridge`）、站源模块运行时（`modulecore`）、更新助手（`cmd/macos_updater`） |
| `native/modulecore/bundled/` | 随包发布的 JS 站源模块，一个目录一个模块 |
| `ios/DuanjuCore/` | 由 `native/core` 编出的 `DuanjuCore.xcframework`，iOS 应用链接它（生成物，不入库） |
| `scripts/` | 构建、打包、上传和收尾检查脚本 |

Flutter / Android / Windows / Linux / Web 版本不在本目录，不要再往这里放。

## 交付与验证

- 直接在本目录维护源码，构建缓存和验证产物放在隐藏目录 `.work/`（聚焦搜索不索引隐藏目录，避免 Launchpad 里出现重复的构建副本）；源码树里不要留 `.app`。
- 改完必须能编过：iOS 用 `python3 scripts/build_ios_native.py --simulator`，macOS 用 `python3 scripts/build_macos_native.py`。
- 真机安装：`python3 scripts/build_ios_native.py --device --install`（需要手机解锁并信任本机）。
- 没有在对应平台上实际跑通的改动，要在回复和 README 里明确标注是开发快照，不能写成已验收。

## 任务收尾检查

本目录是唯一源码目录，不再生成 `../guoapp` 镜像，也不再生成源码压缩包。构建缓存和产物只放在 `.work/` 与 `dist/`，源码树里不要留 `.app`。

每次完成开发、修复或文档修改后，在最终回复之前执行：

```bash
python3 scripts/finish_task.py --message "本次实际完成的变更"
```

脚本校验 `native`、`scripts`、`ios_native`、`macos_native` 和根目录文档的必要文件是否齐备，并检查源码目录内没有残留构建产物（`.app`、`.ipa`、`.dmg`、`.framework`、`.log`、`.zip` 等）。可以单独用 `python3 scripts/sync_source.py --check` 复查；校验不通过先处理原因，不要声称已完成。

新增源码目录或构建输入时，同步维护 `scripts/sync_source.py` 里的收录规则和必需文件列表。

## GitHub 与更新发布

- 源码镜像上传到 `https://github.com/caaaan0415/zhenhaokan`，只在用户明确要求时执行 Git 操作。
- macOS 版本内置自动更新：发版用 `python3 scripts/package_macos_native.py --notes "…"` 打 DMG 和 `native-mac.json`，再用 `python3 scripts/publish_macos_native.py` 上传到 `us:/var/www/zhenhaokan/`（对应 `https://us.csqapp.xyz/zhenhaokan/`）。
- iOS 已关闭 App 内推送更新（免费账号 OTA 在手机上装不上）：`UpdateService` 在 iOS 上不请求清单、不打开 `itms-services`，设置里只显示当前版本。发版仍用 `python3 scripts/build_ios_native.py --ipa` 打 ipa、`python3 scripts/publish_ios_native.py --notes "…"` 上传 ipa 与 `native-ios.json`/`native-ios.plist`（后两者只留给以后可能恢复 OTA 时复用），手动安装（数据线 / Finder / AltStore）覆盖即可。bundle 标识用在机标识 `com.chenshengquan.zhenhaokan.RJ8PT64JWW`（`ios_native/project.yml`），不一致会变第二个 App。
- 每次发版把 `macos_native/project.yml` 的 `CURRENT_PROJECT_VERSION` 加一，否则不会提示更新。

## 代码与资料

- 保持单一 README.md（功能描述与更新日志），不新增零散文档目录；根目录 `PROJECT.md` 是给后续开发的项目基本情况文档（结构、链路、构建验证、现状欠账），新增构建输入或流程变化时同步维护它。
- 不新增解释性注释，必要的编译或工具指令除外；用清晰命名和模块边界表达意图。
- 不提交密钥、个人配置、下载的视频、SDK 或构建缓存。
- 不使用网络图片做验证素材；页面显示海报地址即说明可用，用户直接提供的截图可以查看。
- 未经用户明确要求，不启动子 AGENT。

## 站源模块

`native/modulecore` 是内置的 goja 运行时，按 `guoapp-modules` 组织的模块接口加载 JS 站源，模块文件随 App 打包，请求在设备上完成。

- 现行模块：`huangju`（剧果）、`dsd`（帝果）、`huangguo-video`、`huangguoai`、`huangguo-old`、`huangdou`（黄豆）、`beabox`、`duanju-one`、`ikanbot`、`sorani`、`chaoliu`、`hanime1`、`missav`、`jinguoduanju`（禁果短剧）。
- 增删模块：在 `native/modulecore/bundled/<id>/` 放 `manifest.json` 与 `main.js`（从 guoapp-modules 对应仓库的 tag 下载并核对 sha256），同步更新 `native/core/module_bridge.go` 的别名表和 `ios_native/ZhenHaokan/Features/Source/SourceCatalog.swift` 的频道枚举。
- 播不了的模块（站点播放列表 404、播放器配置为空等）不要留在频道列表里。
- 红果不走模块，仍由 `native/core` 里的 mobileV5 链路实现。

## 红果取流备忘

改 `native/core/provider_hongguo*.go` 前先读这一节，不要回退成旧路径：

- 播放主链路是 mobileV5：先用 `ensureHongguoMobileV5Device` 注册独立设备，再请求 `https://api5-normal-sinfonlinea.fqnovel.com/novel/player/multi_video_model/player/v1`；query 用 `74332` / `7.4.3.32` / `channel=update_64` / `pv_player=74332`，带普通 JSON body，并必须保留 `X-Helios` 和 `X-Medusa`（删掉任一个服务端就返回 200 空正文）。空包时再依次试 `sinfonlineb/player/v1` 和 preload。
- 目录、详情和搜索仍用 `73932` / `7.3.9.32` / `xiaomi_8662_64` 那套签名（`signHongguoPlayerRequest` / `signHongguoRegisteredRequest`），不要改成播放期参数，也不要去掉签名。
- 红果搜索是 `GET /reading/bookapi/search/tab/v/`，和详情共用已注册设备；剧集 tab `tab_type=29` 与短剧/综合 tab `tab_type=11` 各取一次合并，合集类内容（`content_type=1003`）只出现在 tab 11。合集详情用 `POST /novel/player/album_detail/v1/` 取分集（`video_detail` 对合集只回全 0 集）。
- `1004`（普通短剧）和 `1001`（合集里的单条 PUGC 视频）只作为 `mixed_video_id_map` 的键，不要写成顶层 `content_type`。内容类型在搜索 tab、`video_detail`、`album_detail` 阶段记录，播放按记录先用对的键；mobileV5 与 legacy 端点记录空包（30 秒）/报错（5 秒）冷却做健康排序；bytevc2 全不可解时走 OS 播放器兼容参数与 `fallback_api`（`codec_type=3`）协商。远程播放参数 `hg-playback.json`（源文件 `scripts/hg-playback.json`）第一次播放时后台拉取，拉不到用内置默认值。
- 官网只在 `publicVideoSeo` 对上当前这一集时用该集自己的公开地址，没有就保持失败，不要拿别的集冒充。
- 红果的 CENC 加密视频由 FFmpegKit 先解到缓存再交给 AVPlayer，首次播放会有短暂准备。
