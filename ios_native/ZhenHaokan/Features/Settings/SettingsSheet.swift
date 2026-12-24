import SwiftUI

struct SettingsSheet: View {
    @Environment(AppModel.self) private var app
    @Environment(\.dismiss) private var dismiss

    private var appVersion: String {
        let info = Bundle.main.infoDictionary
        let version = info?["CFBundleShortVersionString"] as? String ?? "1.0.0"
        let build = info?["CFBundleVersion"] as? String ?? "1"
        return "\(version) (\(build))"
    }

    #if os(iOS)
    private var backPlacement: ToolbarItemPlacement { .cancellationAction }
    #endif

    private var sheetTitle: String {
        #if os(macOS)
        ""
        #else
        "设置"
        #endif
    }

    var body: some View {
        @Bindable var app = app
        NavigationStack {
            List {
                Section("更新") {
                    LabeledContent("当前版本", value: appVersion)
                    #if os(macOS)
                    Button {
                        UpdateService.shared.checkManually()
                    } label: {
                        HStack {
                            Label("检查更新", systemImage: "arrow.triangle.2.circlepath")
                            Spacer()
                            updateStatus
                        }
                    }
                    .disabled(updateBusy)
                    #endif
                }
                Section("账号") {
                    Button {
                        app.accountSheet = true
                    } label: {
                        HStack {
                            Label("红果账号", systemImage: "person.crop.circle")
                            Spacer()
                            Text(app.account.loggedIn ? (app.account.name.isEmpty ? "已登录" : app.account.name) : "未登录")
                                .foregroundStyle(Palette.textSecondary)
                        }
                    }
                }
                Section("播放") {
                    Toggle("自动下一集", isOn: Binding(
                        get: { app.settings.autoNext },
                        set: { app.settings.autoNext = $0 }
                    ))
                    Toggle("弹幕默认开启", isOn: Binding(
                        get: { app.settings.danmaku },
                        set: { app.settings.danmaku = $0 }
                    ))
                }
                Section {
                    Toggle("大图静音预览", isOn: Binding(
                        get: { app.settings.discoverPreview },
                        set: { app.settings.discoverPreview = $0 }
                    ))
                    Toggle("玻璃效果", isOn: Binding(
                        get: { app.settings.glass },
                        set: { app.settings.glass = $0 }
                    ))
                } header: {
                    Text("发现")
                } footer: {
                    Text("打开后，发现页顶部那张大图会自动播放一段静音预览：取这部剧的续播集，循环播放。所有频道都生效；红果的加密视频会先解密再播，低电量模式下跳过。")
                }
                if !app.channelsUnlocked {
                    Section("频道") {
                        Button {
                            app.settingsSheet = false
                            app.showChannelPassword = true
                        } label: {
                            Label("解锁其他频道", systemImage: "lock.open")
                        }
                    }
                }
                if app.channelsUnlocked {
                    Section("频道") {
                        ForEach(SourceChannel.allCases) { channel in
                            Button {
                                app.setChannel(channel)
                            } label: {
                                HStack {
                                    VStack(alignment: .leading, spacing: 2) {
                                        Text(channel.title)
                                            .foregroundStyle(Palette.textPrimary)
                                        Text(channel.caption)
                                            .font(Typography.badge)
                                            .foregroundStyle(Palette.textTertiary)
                                    }
                                    Spacer()
                                    if app.currentChannel == channel {
                                        Image(systemName: "checkmark").foregroundStyle(Palette.amber)
                                    }
                                }
                            }
                        }
                    }
                }
            }
            .scrollContentBackground(.hidden)
            .background(AppBackground())
            .navigationTitle(sheetTitle)
            .inlineTitleChrome()
            .toolbar {
                #if os(iOS)
                ToolbarItem(placement: backPlacement) {
                    Button("返回", systemImage: "chevron.backward") { dismiss() }
                }
                #endif
            }
            #if os(macOS)
            // macOS 的 sheet 工具栏沉在底栏，返回会离标题很远；改在内容顶部做返回＋标题行。
            .safeAreaInset(edge: .top, spacing: 0) {
                HStack(spacing: 10) {
                    Button {
                        dismiss()
                    } label: {
                        Image(systemName: "chevron.backward")
                            .font(.system(size: 13, weight: .semibold))
                            .foregroundStyle(Palette.textPrimary)
                            .frame(width: 32, height: 32)
                            .background(Circle().fill(Color.white.opacity(0.08)))
                            .overlay(Circle().strokeBorder(Color.white.opacity(0.12), lineWidth: 0.6))
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel("返回")
                    Text("设置")
                        .font(.system(size: 17, weight: .bold))
                        .foregroundStyle(Palette.textPrimary)
                    Spacer(minLength: 0)
                }
                .padding(.horizontal, Metrics.pagePadding)
                .padding(.vertical, 10)
                .background(AppBackground())
            }
            .toolbar(.hidden, for: .windowToolbar)
            #endif
        }
        .tint(Palette.amber)
    }

    #if os(macOS)
    private var updateBusy: Bool {
        switch UpdateService.shared.state {
        case .checking, .downloading:
            return true
        case .idle, .upToDate, .failed:
            return false
        }
    }

    @ViewBuilder
    private var updateStatus: some View {
        switch UpdateService.shared.state {
        case .checking:
            ProgressView().controlSize(.small)
        case .downloading(let progress):
            Text("\(Int((progress * 100).rounded()))%")
                .foregroundStyle(Palette.textSecondary)
        case .upToDate:
            Text("已是最新")
                .font(Typography.badge)
                .foregroundStyle(Palette.textSecondary)
        case .failed(let message):
            Text(message)
                .font(Typography.badge)
                .foregroundStyle(Palette.textSecondary)
                .lineLimit(1)
        case .idle:
            if !UpdateService.shared.availableVersion.isEmpty {
                Text("发现新版本 \(UpdateService.shared.availableVersion)")
                    .font(Typography.badge)
                    .foregroundStyle(Palette.amber)
            }
        }
    }
    #endif
}
