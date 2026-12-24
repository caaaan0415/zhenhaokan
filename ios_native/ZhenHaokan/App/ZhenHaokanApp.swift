import SwiftUI

@main
struct ZhenHaokanApp: App {
    @State private var app = AppModel()

    init() {
        #if os(iOS)
        StatusBarHider.install()
        #endif
    }

    var body: some Scene {
        WindowGroup {
            RootView()
                .environment(app)
                .environment(app.toast)
                .preferredColorScheme(.dark)
                .task {
                    await app.start()
                    #if os(macOS)
                    try? await Task.sleep(for: .seconds(3))
                    #else
                    try? await Task.sleep(for: .seconds(1))
                    #endif
                    UpdateService.shared.checkAutomatically()
                }
                #if os(macOS)
                .frame(minWidth: 280, minHeight: 160)
                #endif
        }
        #if os(macOS)
        .defaultSize(width: 1180, height: 760)
        .commands {
            CommandGroup(after: .appInfo) {
                Button("检查更新…") {
                    UpdateService.shared.checkManually()
                }
            }
            CommandMenu("频道") {
                Button("解锁其他频道…") {
                    app.showChannelPassword = true
                }
                .keyboardShortcut("u", modifiers: [.command, .shift])
                Divider()
                ForEach(SourceChannel.allCases) { channel in
                    Button(app.currentChannel == channel ? "✓ \(channel.title)" : channel.title) {
                        app.setChannel(channel)
                    }
                }
            }
        }
        #endif
    }
}
