import SwiftUI
#if os(iOS)
import UIKit
#endif
#if os(macOS)
import AppKit
#endif

struct MainTabs: View {
    @Environment(AppModel.self) private var app
    @State private var password = ""
    #if os(macOS)
    @State private var sidebarCollapseToken = 0
    @State private var holdTabSelection = false
    @State private var holdGeneration = 0
    #endif

    var body: some View {
        @Bindable var app = app
        tabs
            .modifier(PlayerPresentations(app: app))
            #if os(macOS)
            .background {
                MacTabSidebarLock(playing: app.player != nil, token: sidebarCollapseToken)
                    .allowsHitTesting(false)
            }
            .toolbarVisibility(app.playerFullscreen ? .hidden : .automatic, for: .windowToolbar)
            .onChange(of: app.player?.id) { _, id in
                guard id != nil else { return }
                sidebarCollapseToken += 1
                armTabHold()
            }
            .onChange(of: app.playerFullscreen) { _, _ in
                guard app.player != nil else { return }
                sidebarCollapseToken += 1
                MacPlaybackChrome.beginChromeAdjustment()
                armTabHold()
            }
            .onChange(of: app.selectedTab) { previous, next in
                guard previous != next, app.player != nil else { return }
                if next == app.playbackTab { return }
                if holdTabSelection || MacPlaybackChrome.isAdjustingChrome || MacTabSidebar.isCollapsed() {
                    app.selectedTab = app.playbackTab
                    return
                }
                app.closePlayer()
            }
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
                Text("输入密码后，本次打开可以切换其他频道，其他片源的历史和收藏也会显示。")
            }
    }

    private var tabs: some View {
        @Bindable var app = app
        return TabView(selection: $app.selectedTab) {
            Tab("发现", systemImage: "safari", value: AppTab.discover) {
                macPlaybackRoot(.discover) { DiscoverView() }
            }
            Tab("我的", systemImage: "person.crop.circle", value: AppTab.library) {
                macPlaybackRoot(.library) { LibraryView() }
            }
            Tab("下载", systemImage: "arrow.down.circle", value: AppTab.downloads) {
                macPlaybackRoot(.downloads) { DownloadsView() }
            }
        }
        .tint(Palette.amber)
        .modifier(TabBarPresentation())
    }

    @ViewBuilder
    private func macPlaybackRoot<Content: View>(_ tab: AppTab, @ViewBuilder content: () -> Content) -> some View {
        #if os(macOS)
        if let session = app.player, app.playbackTab == tab, app.selectedTab == tab {
            PlayerScreen(session: session)
        } else {
            content()
        }
        #else
        content()
        #endif
    }

    #if os(macOS)
    private func armTabHold() {
        holdGeneration += 1
        let generation = holdGeneration
        holdTabSelection = true
        Task { @MainActor in
            try? await Task.sleep(for: .milliseconds(1300))
            guard holdGeneration == generation else { return }
            holdTabSelection = false
        }
    }
    #endif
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

#if os(macOS)
@MainActor
private enum MacTabSidebar {
    private static var savedCollapsed: Bool?
    private static var savedWidth: CGFloat = 216
    private static var userOpened = false
    private static var lastAppliedCollapsed: Bool?
    private static var toggleMonitor: Any?
    private static var playing = false
    private static var adjusting = false
    private static weak var host: NSView?

    static func beginForce() {
        userOpened = false
        installToggleMonitor()
    }

    static func isCollapsed() -> Bool {
        guard let window = NSApp.keyWindow ?? NSApp.mainWindow else { return false }
        return collapsedState(in: window) ?? false
    }

    static func bind(playing: Bool, host: NSView?) {
        self.playing = playing
        self.host = host
    }

    static func boundWindow() -> NSWindow? {
        host?.window ?? NSApp.keyWindow ?? NSApp.mainWindow
    }

    static func noteResize() {
        guard playing, !adjusting else { return }
        let window = host?.window ?? NSApp.keyWindow
        if let window, let current = collapsedState(in: window), current != lastAppliedCollapsed {
            userOpened = true
            lastAppliedCollapsed = current
            return
        }
        apply(playing: true, window: window)
    }

    static func apply(playing: Bool, window: NSWindow?) {
        guard !adjusting else { return }
        adjusting = true
        defer { adjusting = false }
        installToggleMonitor()
        guard let window else { return }
        if playing {
            if userOpened { return }
            if savedCollapsed == nil, let current = collapsedState(in: window) {
                savedCollapsed = current
            }
            setCollapsed(true, in: window)
        } else {
            userOpened = false
            if let saved = savedCollapsed {
                setCollapsed(saved, in: window)
                savedCollapsed = nil
            }
        }
        lastAppliedCollapsed = collapsedState(in: window)
    }

    private static func installToggleMonitor() {
        guard toggleMonitor == nil else { return }
        toggleMonitor = NSEvent.addLocalMonitorForEvents(matching: .leftMouseDown) { event in
            guard let hit = event.window?.contentView?.hitTest(event.locationInWindow) else { return event }
            var view: NSView? = hit
            while let current = view {
                if let button = current as? NSButton,
                   button.action == #selector(NSSplitViewController.toggleSidebar(_:)) {
                    Task { @MainActor in
                        userOpened = true
                    }
                }
                view = current.superview
            }
            return event
        }
    }

    private static func collapsedState(in window: NSWindow) -> Bool? {
        if let item = sidebarItem(in: window) {
            return item.isCollapsed
        }
        guard let split = outermostSplit(in: window), split.arrangedSubviews.count >= 2 else { return nil }
        return split.arrangedSubviews[0].frame.width < 8
    }

    private static func setCollapsed(_ collapsed: Bool, in window: NSWindow) {
        if let item = sidebarItem(in: window) {
            if item.isCollapsed != collapsed {
                item.isCollapsed = collapsed
            }
            if item.isCollapsed == collapsed { return }
        }
        guard let split = outermostSplit(in: window), split.arrangedSubviews.count >= 2 else { return }
        let leading = split.arrangedSubviews[0]
        if collapsed {
            if leading.frame.width < 8 { return }
            savedWidth = leading.frame.width
            split.setPosition(split.minPossiblePositionOfDivider(at: 0), ofDividerAt: 0)
            if leading.frame.width >= 8 {
                split.setPosition(0, ofDividerAt: 0)
            }
        } else if leading.frame.width < 8 {
            split.setPosition(max(savedWidth, 160), ofDividerAt: 0)
        }
    }

    private static func sidebarItem(in window: NSWindow) -> NSSplitViewItem? {
        guard let split = outermostSplit(in: window) else { return nil }
        guard let controller = controller(for: split, in: window) else { return nil }
        if let sidebar = controller.splitViewItems.first(where: { $0.behavior == .sidebar }) {
            return sidebar
        }
        guard let leading = controller.splitViewItems.first, controller.splitViewItems.count >= 2 else { return nil }
        return leading
    }

    private static func controller(for split: NSSplitView, in window: NSWindow) -> NSSplitViewController? {
        if let controller = split.nextResponder as? NSSplitViewController, controller.splitView === split {
            return controller
        }
        return findController(window.contentViewController, matching: split)
    }

    private static func findController(_ controller: NSViewController?, matching split: NSSplitView) -> NSSplitViewController? {
        guard let controller else { return nil }
        if let splitController = controller as? NSSplitViewController, splitController.splitView === split {
            return splitController
        }
        for child in controller.children {
            if let found = findController(child, matching: split) { return found }
        }
        return nil
    }

    private static func outermostSplit(in window: NSWindow) -> NSSplitView? {
        guard let root = window.contentView else { return nil }
        var queue = [root]
        var index = 0
        while index < queue.count {
            let view = queue[index]
            index += 1
            if let split = view as? NSSplitView, split.isVertical, split.arrangedSubviews.count >= 2 {
                return split
            }
            queue.append(contentsOf: view.subviews)
        }
        return nil
    }
}

private struct MacTabSidebarLock: NSViewRepresentable {
    var playing: Bool
    var token: Int

    func makeNSView(context: Context) -> NSView {
        NSView(frame: .zero)
    }

    func updateNSView(_ view: NSView, context: Context) {
        let tokenChanged = token != context.coordinator.token
        let playingChanged = playing != context.coordinator.playing
        if tokenChanged {
            MacTabSidebar.beginForce()
        }
        context.coordinator.playing = playing
        context.coordinator.token = token
        context.coordinator.host = view
        if tokenChanged || playingChanged || context.coordinator.needsSchedule {
            context.coordinator.schedule()
        }
    }

    func makeCoordinator() -> Coordinator { Coordinator() }

    final class Coordinator {
        var playing = false
        var token = 0
        var needsSchedule = true
        weak var host: NSView?
        private var task: Task<Void, Never>?
        private var resizeObserver: NSObjectProtocol?

        @MainActor
        func schedule() {
            needsSchedule = false
            attachResizeObserver()
            task?.cancel()
            let playing = playing
            MacTabSidebar.bind(playing: playing, host: host)
            task = Task { @MainActor in
                let delays: [Duration] = playing
                    ? [.zero, .milliseconds(200), .milliseconds(600), .milliseconds(1100)]
                    : [.zero, .milliseconds(250)]
                for delay in delays {
                    if delay != .zero {
                        try? await Task.sleep(for: delay)
                    }
                    guard !Task.isCancelled else { return }
                    MacTabSidebar.apply(
                        playing: playing,
                        window: MacTabSidebar.boundWindow()
                    )
                }
            }
        }

        private func attachResizeObserver() {
            guard resizeObserver == nil else { return }
            resizeObserver = NotificationCenter.default.addObserver(
                forName: NSSplitView.didResizeSubviewsNotification,
                object: nil,
                queue: .main
            ) { _ in
                MainActor.assumeIsolated {
                    MacTabSidebar.noteResize()
                }
            }
        }
    }
}
#endif
