import AVFoundation
import SwiftUI

#if os(macOS)
import AppKit
#endif

struct PlayerScreen: View {
    @Environment(AppModel.self) private var app
    @Environment(\.dismiss) private var dismiss
    let session: PlayerSession
    @State private var model: PlayerModel?
    @State private var pip = PiPManager()

    var body: some View {
        ZStack {
            Color.black.ignoresSafeArea()
            if let model {
                PlayerContentView(model: model, pip: pip) {
                    model.saveProgressNow()
                    #if os(macOS)
                    app.closePlayer()
                    #else
                    dismiss()
                    #endif
                }
            } else {
                ProgressView().tint(Palette.amber)
            }
        }
        .preferredColorScheme(.dark)
        .modifier(FullscreenChrome(hidden: model?.isFullscreen ?? false))
        .task {
            guard model == nil else { return }
            let created = PlayerModel(session: session, app: app)
            model = created
            await created.start()
        }
        .onDisappear {
            model?.close()
            app.playerFullscreen = false
            #if os(iOS)
            app.fold.apply([])
            #endif
            #if os(macOS)
            MacPlaybackChrome.sync(videoFullscreen: false)
            #endif
        }
    }
}

private struct PlayerContentView: View {
    @Bindable var model: PlayerModel
    let pip: PiPManager
    let onClose: () -> Void

    @Environment(\.horizontalSizeClass) private var horizontalSize
    @Environment(\.verticalSizeClass) private var verticalSize
    @Environment(\.scenePhase) private var scenePhase
    @State private var hideTask: Task<Void, Never>?
    @State private var showDetail = false

    private var isRegular: Bool { horizontalSize == .regular && verticalSize == .regular }
    private var isPortraitPhone: Bool { horizontalSize == .compact && verticalSize == .regular }
    private var showsOverlayControls: Bool { true }

    var body: some View {
        Group {
            if let division = model.app.fold.proppedSplit, !model.isFullscreen {
                proppedLayout(division)
            } else if isRegular, !model.isFullscreen {
                regularLayout
            } else {
                fillLayout
            }
        }
        .background(Color.black)
        .background {
            #if os(iOS)
            ReservedRegionProbe { regions in
                model.app.fold.apply(regions)
            }
            .ignoresSafeArea()
            #endif
        }
        .sheet(isPresented: $model.showEpisodes) {
            EpisodeSheet(
                episodes: model.episodes,
                current: model.episodeNumber,
                seasons: model.seasons,
                currentSeasonID: model.drama.id,
                onSeason: { model.openSeason($0, episode: 1) }
            ) { number in
                model.selectEpisode(number)
            }
            .presentationDetents([.medium, .large])
            .presentationDragIndicator(.visible)
            .presentationBackground(.regularMaterial)
        }
        .sheet(isPresented: $model.showSources) {
            SourcePickerSheet(drama: model.drama) { group in
                Task { await model.switchSource(to: group) }
            }
            .presentationDetents([.height(430)])
            .presentationDragIndicator(.visible)
            .presentationBackground(.regularMaterial)
        }
        .sheet(isPresented: $model.showPicture) {
            PictureSheet(model: model)
                .presentationDetents([.height(440)])
                .presentationDragIndicator(.visible)
                .presentationBackground(.regularMaterial)
        }
        .sheet(isPresented: $showDetail) {
            DramaDetailView(drama: model.drama)
                .presentationDetents([.large])
        }
        .onAppear {
            scheduleHide()
            applyStatusBar(model.isFullscreen)
        }
        .onChange(of: model.isFullscreen) { _, hidden in
            applyStatusBar(hidden)
            model.app.playerFullscreen = hidden
            #if os(macOS)
            MacPlaybackChrome.sync(videoFullscreen: hidden)
            let desired = hidden
            Task { @MainActor in
                try? await Task.sleep(for: .milliseconds(450))
                guard model.isFullscreen == desired else { return }
                MacPlaybackChrome.reapply(videoFullscreen: desired)
            }
            #endif
        }
        .onChange(of: model.state) { _, _ in scheduleHide() }
        .onChange(of: scenePhase) { _, phase in
            model.handleScenePhase(phase)
        }
        .onChange(of: pip.failureMessage) { _, message in
            guard !message.isEmpty else { return }
            model.app.toast.show(message, style: .error)
        }
        .onDisappear { hideTask?.cancel() }
    }

    private func proppedLayout(_ division: FoldState.Region) -> some View {
        GeometryReader { proxy in
            let hinge = min(max(division.frame.height, 1), 28)
            let lowerMin: CGFloat = 236
            let topLimit = max(proxy.size.height - hinge - lowerMin, 80)
            let top = min(max(division.frame.minY, 80), topLimit)
            VStack(spacing: 0) {
                ZStack(alignment: .top) {
                    videoPane(fill: true, gravity: .resizeAspectFill)
                    danmakuLayer(topInset: 52, bottomInset: 6)
                    topBar
                        .safeAreaPadding(.top, 4)
                }
                .frame(maxWidth: .infinity)
                .frame(height: top)
                .clipped()
                .background(Color.black)
                Color.black
                    .frame(height: hinge)
                    .accessibilityHidden(true)
                deckControls
                    .safeAreaPadding(.bottom, 6)
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
                    .background(Palette.background)
            }
        }
        .ignoresSafeArea()
    }

    private var portraitLayout: some View {
        VStack(spacing: 0) {
            topBar
            videoPane(fill: false)
                .overlay { danmakuLayer(topInset: 10, bottomInset: 10) }
            controlsPanel
                .padding(.top, 22)
            Spacer(minLength: 0)
        }
    }

    private func danmakuLayer(topInset: CGFloat, bottomInset: CGFloat) -> some View {
        DanmakuOverlay(
            items: model.danmakuItems,
            position: model.position,
            enabled: model.danmakuSupported,
            rate: model.rate,
            playing: model.state == .playing,
            topInset: topInset,
            bottomInset: bottomInset
        )
    }

    private var fillLayout: some View {
        ZStack {
            videoPane(fill: true)
                .ignoresSafeArea()
            LinearGradient(
                stops: [
                    .init(color: .black.opacity(0.6), location: 0),
                    .init(color: .clear, location: 0.25),
                    .init(color: .clear, location: 0.62),
                    .init(color: .black.opacity(0.82), location: 1),
                ],
                startPoint: .top,
                endPoint: .bottom
            )
            .ignoresSafeArea()
            .allowsHitTesting(false)
            danmakuLayer(topInset: 56, bottomInset: 8)
                .safeAreaPadding(.top, 0)
            VStack(spacing: 0) {
                if model.controlsVisible { topBar.transition(.opacity) }
                Spacer()
                if model.controlsVisible {
                    controlsPanel
                        .padding(.bottom, 10)
                        .transition(.opacity)
                }
            }
            .safeAreaPadding(.top)
        }
    }

    private var regularLayout: some View {
        HStack(spacing: 0) {
            ZStack {
                videoPane(fill: true)
                LinearGradient(
                    stops: [
                        .init(color: .black.opacity(0.6), location: 0),
                        .init(color: .clear, location: 0.2),
                        .init(color: .clear, location: 0.65),
                        .init(color: .black.opacity(0.8), location: 1),
                    ],
                    startPoint: .top,
                    endPoint: .bottom
                )
                .allowsHitTesting(false)
                danmakuLayer(topInset: 56, bottomInset: 8)
                VStack(spacing: 0) {
                    topBar
                    Spacer()
                    if model.controlsVisible {
                        controlsPanel.padding(.bottom, 12).transition(.opacity)
                    }
                }
            }
            .frame(maxWidth: .infinity)
            if model.app.fold.gapWidth > 0, model.app.fold.splitsVertically {
                Color.black.frame(width: model.app.fold.gapWidth)
            }
            sidePanel
                .frame(width: 330)
                .background(Palette.background)
        }
        .ignoresSafeArea(edges: .horizontal)
    }

    private var topBar: some View {
        HStack(spacing: 6) {
            Button(action: onClose) {
                Image(systemName: "chevron.left")
                    .font(.system(size: 18, weight: .semibold))
                    .foregroundStyle(Palette.textPrimary)
                    .frame(width: 44, height: 44)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .keyboardShortcut(.cancelAction)
            .accessibilityLabel("返回")

            VStack(alignment: .leading, spacing: 1) {
                Text(model.title)
                    .font(.system(.subheadline, weight: .semibold))
                    .foregroundStyle(Palette.textPrimary)
                    .lineLimit(1)
                Text("第\(model.episodeNumber)集")
                    .font(Typography.badge)
                    .foregroundStyle(Palette.textSecondary)
            }
            Spacer(minLength: 4)
            AirPlayButton()
                .frame(width: 40, height: 44)
            if pip.isPossible {
                Button {
                    PlayerDiagnostics.log("pip button tap active=\(pip.isActive)")
                    if !pip.toggle() {
                        model.app.toast.show(pip.failureMessage.isEmpty ? "画中画暂不可用" : pip.failureMessage, style: .info)
                    }
                } label: {
                    Image(systemName: pip.isActive ? "pip.exit" : "pip.enter")
                        .font(.system(size: 17, weight: .semibold))
                        .foregroundStyle(Palette.textPrimary)
                        .frame(width: 40, height: 44)
                }
                .buttonStyle(.plain)
                .accessibilityLabel("画中画")
            }
            Menu {
                Button("剧集详情", systemImage: "info.circle") { showDetail = true }
                Button("下载本集", systemImage: "arrow.down.circle") { model.downloadCurrent() }
                Toggle("自动下一集", isOn: Binding(
                    get: { model.autoNext },
                    set: {
                        model.autoNext = $0
                        model.app.settings.autoNext = $0
                    }
                ))
                Button("画面设置", systemImage: "slider.horizontal.3") { model.showPicture = true }
            } label: {
                Image(systemName: "ellipsis")
                    .font(.system(size: 18, weight: .bold))
                    .foregroundStyle(Palette.textPrimary)
                    .frame(width: 40, height: 44)
            }
            .menuIndicator(.hidden)
            #if os(macOS)
            .menuStyle(.borderlessButton)
            .buttonStyle(.plain)
            #endif
            .accessibilityLabel("更多")
        }
        .padding(.horizontal, 6)
        .padding(.vertical, 2)
    }

    private func videoPane(fill: Bool, gravity: AVLayerVideoGravity? = nil) -> some View {
        let resolved = gravity ?? model.aspect.gravity
        return Group {
            if fill {
                videoContent(gravity: resolved)
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else {
                videoContent(gravity: resolved)
                    .aspectRatio(16.0 / 9.0, contentMode: .fit)
                    .frame(maxWidth: .infinity)
            }
        }
        .clipped()
    }

    private func videoContent(gravity: AVLayerVideoGravity) -> some View {
        ZStack {
            Color.black
            PlayerSurface(player: model.player, gravity: gravity) { layer in
                pip.attach(layer: layer)
            }
            gestureLayer
            if model.state == .loading || (model.state == .buffering && model.position < 0.5) {
                VStack(spacing: 10) {
                    ProgressView()
                        .controlSize(.large)
                        .tint(Palette.amber)
                    if !model.loadingMessage.isEmpty {
                        Text(model.loadingMessage)
                            .font(Typography.caption)
                            .foregroundStyle(Palette.textSecondary)
                    }
                }
            }
            if model.state == .failed, let error = model.error {
                failureOverlay(error)
            }
            if model.state == .ended {
                endedOverlay
            }
        }
    }

    private var gestureLayer: some View {
        GeometryReader { proxy in
            Color.clear
                .contentShape(Rectangle())
                .onTapGesture {
                    toggleControls()
                }
                .gesture(
                    SpatialTapGesture(count: 2)
                        .onEnded { value in
                            if value.location.x < proxy.size.width / 2 {
                                model.skip(-10)
                            } else {
                                model.skip(10)
                            }
                        }
                )
        }
    }

    private func failureOverlay(_ message: String) -> some View {
        VStack(spacing: 12) {
            Image(systemName: "exclamationmark.triangle.fill")
                .font(.system(size: 26))
                .foregroundStyle(Palette.amber)
            Text(message)
                .font(Typography.body)
                .foregroundStyle(Palette.textPrimary)
                .multilineTextAlignment(.center)
                .padding(.horizontal, 24)
            HStack(spacing: 10) {
                GlassCapsuleButton(title: "重试", systemImage: "arrow.clockwise", prominent: true) {
                    model.retry()
                }
                GlassCapsuleButton(title: "换源") {
                    model.showSources = true
                }
            }
        }
        .padding(20)
        .background(.regularMaterial, in: RoundedRectangle(cornerRadius: 16, style: .continuous))
    }

    private var endedOverlay: some View {
        VStack(spacing: 12) {
            Text("已播完")
                .font(.system(.headline, weight: .bold))
                .foregroundStyle(Palette.textPrimary)
            HStack(spacing: 10) {
                GlassCapsuleButton(title: "重播", systemImage: "arrow.counterclockwise") {
                    model.seek(to: 0)
                    model.playIfPaused()
                }
                if model.canGoNext {
                    GlassCapsuleButton(title: "下一集", systemImage: "forward.end.fill", prominent: true) {
                        model.next()
                    }
                }
            }
        }
        .padding(20)
        .background(.regularMaterial, in: RoundedRectangle(cornerRadius: 16, style: .continuous))
    }

    private var controlsPanel: some View {
        VStack(spacing: 12) {
            TransportControls(
                state: model.state,
                canPrevious: model.canGoPrevious,
                canNext: model.canGoNext,
                onPrevious: { model.previous() },
                onNext: { model.next() },
                onBack10: { model.skip(-10) },
                onForward10: { model.skip(10) },
                onToggle: { model.togglePlayPause() }
            )
            PlayerScrubber(position: model.position, duration: model.duration) { value in
                model.seek(to: value)
            }
            pillRow
        }
        .padding(.horizontal, Metrics.pagePadding)
    }

    private var deckControls: some View {
        GeometryReader { proxy in
            let meter = min(156, max(92, proxy.size.height * 0.42))
            VStack(spacing: 0) {
                Spacer(minLength: 6)
                HStack(alignment: .center, spacing: 6) {
                    DeckMeter(systemImage: "sun.max.fill", label: "亮度", value: model.brightness, length: meter) {
                        model.setBrightness($0)
                    }
                    Spacer(minLength: 0)
                    DeckTransport(
                        state: model.state,
                        canPrevious: model.canGoPrevious,
                        canNext: model.canGoNext,
                        onPrevious: { model.previous() },
                        onNext: { model.next() },
                        onBack10: { model.skip(-10) },
                        onForward10: { model.skip(10) },
                        onToggle: { model.togglePlayPause() }
                    )
                    Spacer(minLength: 0)
                    DeckMeter(
                        systemImage: model.volume > 0.01 ? "speaker.wave.2.fill" : "speaker.slash.fill",
                        label: "音量",
                        value: model.volume,
                        length: meter
                    ) {
                        model.setVolume($0)
                    }
                }
                .padding(.horizontal, 8)
                Spacer(minLength: 8)
                pillRow
                    .padding(.horizontal, Metrics.pagePadding)
                    .padding(.bottom, 8)
                PlayerScrubber(position: model.position, duration: model.duration, inlineTimes: true) { value in
                    model.seek(to: value)
                }
                .padding(.horizontal, 16)
                .padding(.bottom, 2)
            }
            .frame(width: proxy.size.width, height: proxy.size.height)
        }
    }

    private var pillRow: some View {
        ScrollView(.horizontal) {
            HStack(spacing: 7) {
                PlayerPill(title: "选集", systemImage: "list.number") {
                    model.showEpisodes = true
                }
                PlayerPillMenu(title: rateLabel) {
                    ForEach([0.5, 0.75, 1.0, 1.25, 1.5, 2.0], id: \.self) { value in
                        Button(rateLabel(value)) {
                            model.setRate(value)
                        }
                    }
                }
                PlayerPill(title: "画面", systemImage: "slider.horizontal.3") {
                    model.showPicture = true
                }
                PlayerPill(title: "弹幕", systemImage: "text.bubble", selected: model.danmakuSupported) {
                    model.toggleDanmaku()
                }
                Spacer(minLength: 0)
                PlayerPill(title: model.isFullscreen ? "退出全屏" : "全屏", systemImage: model.isFullscreen ? "arrow.down.right.and.arrow.up.left" : "arrow.up.left.and.arrow.down.right") {
                    toggleFullscreen()
                }
            }
        }
        .scrollIndicators(.hidden)
    }

    private var sidePanel: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack {
                Text("选集 · 共 \(model.episodes.count) 集")
                    .font(.system(.subheadline, weight: .bold))
                    .foregroundStyle(Palette.textPrimary)
                Spacer()
                Text("第\(model.episodeNumber)集")
                    .font(Typography.badge)
                    .foregroundStyle(Palette.amber)
            }
            if model.seasons.count >= 2 {
                SeasonStrip(seasons: model.seasons, currentID: model.drama.id) { season in
                    model.openSeason(season, episode: 1)
                }
            }
            ScrollView {
                LazyVGrid(columns: Array(repeating: GridItem(.flexible(), spacing: 7), count: 4), spacing: 7) {
                    ForEach(model.episodes) { episode in
                        Button {
                            model.selectEpisode(episode.number)
                        } label: {
                            Text("\(episode.number)")
                                .font(.system(.footnote, weight: .semibold))
                                .foregroundStyle(episode.number == model.episodeNumber ? Palette.amber : Palette.textPrimary)
                                .frame(maxWidth: .infinity)
                                .frame(height: 38)
                                .background(
                                    RoundedRectangle(cornerRadius: 9, style: .continuous)
                                        .fill(episode.number == model.episodeNumber ? Palette.amber.opacity(0.2) : Color.white.opacity(0.06))
                                )
                        }
                        .buttonStyle(.plain)
                    }
                }
                .padding(.bottom, 10)
            }
            .scrollIndicators(.hidden)
            Divider().overlay(Palette.separator)
            Text("片源")
                .font(Typography.caption)
                .foregroundStyle(Palette.textSecondary)
            ForEach(SourceSwitcher.selections(for: model.drama, app: model.app)) { selection in
                Button {
                    Task { await model.switchSource(to: selection.group) }
                } label: {
                    HStack {
                        Text(selection.group.title)
                            .font(.system(.subheadline, weight: .medium))
                            .foregroundStyle(selection.enabled ? Palette.textPrimary : Palette.textTertiary)
                        Spacer()
                        if selection.isCurrent {
                            Image(systemName: "checkmark").foregroundStyle(Palette.amber)
                        } else if !selection.enabled {
                            Text("暂不可用").font(Typography.badge).foregroundStyle(Palette.textTertiary)
                        }
                    }
                    .padding(.vertical, 6)
                }
                .buttonStyle(.plain)
                .disabled(!selection.enabled)
            }
            Spacer(minLength: 0)
        }
        .padding(14)
    }


    private func toggleFullscreen() {
        withAnimation(Motion.soft) {
            model.isFullscreen.toggle()
        }
        #if os(iOS)
        if model.isFullscreen {
            OrientationController.landscape()
        } else {
            OrientationController.portrait()
        }
        #endif
        scheduleHide()
    }

    private var rateLabel: String {
        model.rate == 1 ? "1.0x" : String(format: "%.2gx", model.rate)
    }

    private func rateLabel(_ value: Double) -> String {
        value == 1 ? "1.0x" : String(format: "%.2gx", value)
    }

    private func qualityLabel(_ value: Int) -> String {
        switch value {
        case 1080: return "1080P"
        case 720: return "720P"
        case 480: return "480P"
        default: return value >= 1080 ? "1080P" : "\(value)P"
        }
    }

    private func toggleControls() {
        if showsOverlayControls {
            withAnimation(Motion.quick) {
                model.controlsVisible.toggle()
            }
            scheduleHide()
        }
    }

    private func scheduleHide() {
        hideTask?.cancel()
        guard showsOverlayControls else { return }
        guard model.state == .playing else {
            model.controlsVisible = true
            return
        }
        hideTask = Task {
            try? await Task.sleep(nanoseconds: 4_000_000_000)
            guard !Task.isCancelled else { return }
            if model.state == .playing {
                withAnimation(Motion.quick) {
                    model.controlsVisible = false
                }
            }
        }
    }

    private func applyStatusBar(_ hidden: Bool) {
        #if os(iOS)
        StatusBarHider.shared.setHidden(hidden)
        #else
        _ = hidden
        #endif
    }
}

private struct FullscreenChrome: ViewModifier {
    let hidden: Bool

    func body(content: Content) -> some View {
        #if os(iOS)
        content
            .statusBarHidden(hidden)
            .persistentSystemOverlays(hidden ? .hidden : .automatic)
        #else
        content
            .ignoresSafeArea(edges: hidden ? .all : [])
        #endif
    }
}

#if os(macOS)
@MainActor
private enum MacPlaybackChrome {
    private struct Snapshot {
        var titleVisibility: NSWindow.TitleVisibility
        var transparent: Bool
        var separator: NSTitlebarSeparatorStyle
        var toolbarVisible: Bool
        var fullSize: Bool
    }

    private static var requestedFullscreen: Bool?
    private static var snapshot: Snapshot?

    static func sync(videoFullscreen: Bool) {
        guard let window = NSApp.keyWindow ?? NSApp.mainWindow else { return }
        if videoFullscreen, snapshot == nil {
            snapshot = Snapshot(
                titleVisibility: window.titleVisibility,
                transparent: window.titlebarAppearsTransparent,
                separator: window.titlebarSeparatorStyle,
                toolbarVisible: window.toolbar?.isVisible ?? true,
                fullSize: window.styleMask.contains(.fullSizeContentView)
            )
        }
        if requestedFullscreen != videoFullscreen {
            let isFull = window.styleMask.contains(.fullScreen)
            if videoFullscreen != isFull {
                window.toggleFullScreen(nil)
            }
            requestedFullscreen = videoFullscreen
        }
        reapply(videoFullscreen: videoFullscreen, to: window)
    }

    static func reapply(videoFullscreen: Bool) {
        guard let window = NSApp.keyWindow ?? NSApp.mainWindow else { return }
        reapply(videoFullscreen: videoFullscreen, to: window)
    }

    static func reapply(videoFullscreen: Bool, to window: NSWindow) {
        if videoFullscreen {
            window.titleVisibility = .hidden
            window.titlebarAppearsTransparent = true
            window.titlebarSeparatorStyle = .none
            window.toolbar?.isVisible = false
            window.styleMask.insert(.fullSizeContentView)
        } else if let saved = snapshot {
            window.titleVisibility = saved.titleVisibility
            window.titlebarAppearsTransparent = saved.transparent
            window.titlebarSeparatorStyle = saved.separator
            window.toolbar?.isVisible = saved.toolbarVisible
            if saved.fullSize {
                window.styleMask.insert(.fullSizeContentView)
            } else {
                window.styleMask.remove(.fullSizeContentView)
            }
            snapshot = nil
        }
    }
}
#endif

