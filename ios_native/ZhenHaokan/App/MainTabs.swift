import SwiftUI
#if os(iOS)
import UIKit
#endif

struct MainTabs: View {
    @Environment(AppModel.self) private var app
    @State private var password = ""

    var body: some View {
        @Bindable var app = app
        ZStack {
            tabs
                .background(unlockBridge)
            #if os(macOS)
            if let session = app.player {
                PlayerScreen(session: session)
                    .transition(.opacity)
            }
            #endif
        }
        .modifier(PlayerPresentations(app: app))
        #if os(macOS)
        .toolbarVisibility(app.playerFullscreen ? .hidden : .automatic, for: .windowToolbar)
        #endif
        .alert("输入密码", isPresented: $app.showChannelPassword) {
                SecureField("密码", text: $password)
                Button("取消", role: .cancel) { password = "" }
                Button("解锁") {
                    let value = password
                    password = ""
                    _ = app.unlockChannels(value)
                }
            } message: {
                Text("输入密码后，本次打开可以切换其他频道。")
            }
    }

    private var tabs: some View {
        @Bindable var app = app
        return TabView(selection: $app.selectedTab) {
            Tab("发现", systemImage: "safari", value: AppTab.discover) {
                DiscoverView()
            }
            Tab("我的", systemImage: "person.crop.circle", value: AppTab.library) {
                LibraryView()
            }
            Tab("下载", systemImage: "arrow.down.circle", value: AppTab.downloads) {
                DownloadsView()
            }
        }
        .tint(Palette.amber)
        .modifier(TabBarPresentation())
    }

    @ViewBuilder
    private var unlockBridge: some View {
        #if os(iOS)
        TabBarLongPressBridge {
            guard !app.channelsUnlocked else { return }
            app.showChannelPassword = true
        }
        .allowsHitTesting(false)
        #else
        Color.clear
        #endif
    }
}

private struct TabBarPresentation: ViewModifier {
    func body(content: Content) -> some View {
        #if os(iOS)
        if UIDevice.current.userInterfaceIdiom == .pad {
            content
                .tabBarMinimizeBehavior(.onScrollDown)
                .tabViewStyle(.sidebarAdaptable)
        } else {
            content
                .tabBarMinimizeBehavior(.onScrollDown)
                .tabViewStyle(.tabBarOnly)
        }
        #else
        content
            .tabViewStyle(.sidebarAdaptable)
        #endif
    }
}

private struct PlayerPresentations: ViewModifier {
    @Bindable var app: AppModel

    func body(content: Content) -> some View {
        content
            .modifier(PlayerCoverPresentation(app: app))
            .modifier(FullscreenBoolPresentation(isPresented: $app.searchSheet) {
                SearchView()
            })
            .sheet(item: $app.sheet) { sheet in
                switch sheet {
                case .account:
                    AccountSheet()
                        .modifier(SheetSize(width: 460, height: 620))
                case .settings:
                    SettingsSheet()
                        .modifier(SheetSize(width: 480, height: 600))
                case .detail(let drama):
                    DramaDetailView(drama: drama)
                        .modifier(SheetSize(width: 900, height: 700))
                }
            }
    }
}

private struct FullscreenBoolPresentation<Overlay: View>: ViewModifier {
    @Binding var isPresented: Bool
    let overlay: () -> Overlay

    init(isPresented: Binding<Bool>, @ViewBuilder content: @escaping () -> Overlay) {
        _isPresented = isPresented
        self.overlay = content
    }

    func body(content: Content) -> some View {
        #if os(iOS)
        content.fullScreenCover(isPresented: $isPresented, content: overlay)
        #else
        content.sheet(isPresented: $isPresented, content: overlay)
        #endif
    }
}

private struct PlayerCoverPresentation: ViewModifier {
    @Bindable var app: AppModel

    func body(content: Content) -> some View {
        #if os(iOS)
        content.fullScreenCover(item: $app.player) { session in
            PlayerScreen(session: session)
        }
        #else
        content
        #endif
    }
}

private struct FullscreenItemPresentation<Item: Identifiable, Overlay: View>: ViewModifier {
    @Binding var item: Item?
    let overlay: (Item) -> Overlay

    init(item: Binding<Item?>, @ViewBuilder content: @escaping (Item) -> Overlay) {
        _item = item
        self.overlay = content
    }

    func body(content: Content) -> some View {
        #if os(iOS)
        content.fullScreenCover(item: $item, content: overlay)
        #else
        content.sheet(item: $item, content: overlay)
        #endif
    }
}

private struct SheetSize: ViewModifier {
    let width: CGFloat
    let height: CGFloat

    func body(content: Content) -> some View {
        #if os(macOS)
        content.frame(width: width, height: height)
        #else
        content
        #endif
    }
}
