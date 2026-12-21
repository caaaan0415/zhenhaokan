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
            #if os(macOS)
            Color.black.ignoresSafeArea(edges: (model?.isFullscreen ?? false) ? .all : [.horizontal, .bottom])
            #else
            Color.black.ignoresSafeArea()
            #endif
            if let model {
                PlayerContentView(model: model, pip: pip) {
                    model.close()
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
    @State private var episodesOpen = true
    @State private var livePictureAdjustments = PictureAdjustments()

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
        .task(id: model.drama.id) { await model.loadSeasonsIfNeeded() }
        .background(Color.black)
        .background {
            #if os(iOS)
            ReservedRegionProbe { regions in
                model.app.fold.apply(regions)
            }
            .ignoresSafeArea()
            #endif
        }
        #if os(iOS)
        .background {
            SystemVolumeHost(bridge: model.systemVolume)
                .frame(width: 2, height: 2)
                .opacity(0.01)
                .allowsHitTesting(false)
        }
        #endif
        #if os(macOS)
        .background {
            Button("返回", action: {
                if model.isFullscreen {
                    model.isFullscreen = false
                } else {
                    onClose()
                }
            })
            .keyboardShortcut(.cancelAction)
            .frame(width: 0, height: 0)
            .opacity(0)
        }
        #endif
        .sheet(isPresented: $model.showEpisodes) {
            EpisodeSheet(model: model)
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
        .sheet(isPresented: $showDetail) {
            DramaDetailView(drama: model.drama)
                .presentationDetents([.large])
        }
        .onAppear {
            scheduleHide()
            applyStatusBar(model.isFullscreen)
        }
        #if os(macOS)
        .background {
            MacPlaybackKeys(
                enabled: !model.showEpisodes && !model.showSources && !model.showPicture && !showDetail,
                onToggle: { model.togglePlayPause() },
                onBack: { model.skip(-10) },
                onForward: { model.skip(10) }
            )
            .allowsHitTesting(false)
        }
        #endif
        .onChange(of: model.isFullscreen) { _, hidden in
            applyStatusBar(hidden)
            model.app.playerFullscreen = hidden
            PlayerDiagnostics.log("fullscreen \(hidden) episode=\(model.episodeNumber)")
            #if os(macOS)
            MacPlaybackChrome.sync(videoFullscreen: hidden)
            let desired = hidden
            Task { @MainActor in
                for _ in 0..<2 {
                    try? await Task.sleep(for: .milliseconds(400))
                    guard model.isFullscreen == desired else { return }
                    MacPlaybackChrome.reapply(videoFullscreen: desired)
                }
            }
            #endif
        }
        .onChange(of: model.state) { _, _ in scheduleHide() }
        .onChange(of: livePictureAdjustments) { _, next in
            guard model.showPicture else { return }
            model.previewPictureAdjustments(next)
        }
        .onChange(of: scenePhase) { _, phase in
            model.handleScenePhase(phase)
            #if os(iOS)
            // 回前台时画中画浮窗还活着：停掉它，画面回主屏继续播，不停在占位页。
            if phase == .active, pip.isActive {
                pip.stop()
            }
            #endif
        }
        .onChange(of: pip.failureMessage) { _, message in
            guard !message.isEmpty else { return }
            model.app.toast.show(message, style: .error)
        }
        .onAppear {
            PlayerDiagnostics.log("player view appear episode=\(model.episodeNumber)")
        }
        .onDisappear {
            PlayerDiagnostics.log("player view disappear episode=\(model.episodeNumber) background=\(model.inBackgroundLog)")
            hideTask?.cancel()
        }
    }

    private func proppedLayout(_ division: FoldState.Region) -> some View {
        GeometryReader { proxy in
            let hinge = min(max(division.frame.height, 1), proxy.size.height * 0.22)
            let lowerMin: CGFloat = 188
            let topLimit = max(proxy.size.height - hinge - lowerMin, 80)
            let top = min(max(division.frame.minY, 80), topLimit)
            VStack(spacing: 0) {
                ZStack(alignment: .top) {
                    videoPane(fill: true)
                    danmakuLayer(topInset: 8, bottomInset: 6)
                }
                .frame(maxWidth: .infinity)
                .frame(height: top)
                .clipped()
                .background(Color.black)
                Color.black
                    .frame(height: hinge)
                    .accessibilityHidden(true)
                ViewThatFits(in: .vertical) {
                    deckControls.fixedSize(horizontal: false, vertical: true)
                    ScrollView { deckControls }
                }
                    .padding(.top, max(division.margins.bottom, 12))
                    .safeAreaPadding(.bottom, 8)
                    .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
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

    private var pictureQualityOptions: [Int] {
        var values = [0]
        for value in model.qualities where !values.contains(value) {
            values.append(value)
        }
        return values
    }

    private var overlayDanmakuBottom: CGFloat {
        model.controlsVisible ? 168 : 28
    }

    private var topScrimOpacity: Double {
        #if os(macOS)
        return 0.42
        #else
        return 0.62
        #endif
    }

    private var bottomScrimOpacity: Double {
        #if os(macOS)
        return 0.55
        #else
        return 0.78
        #endif
    }

    private func danmakuLayer(topInset: CGFloat, bottomInset: CGFloat) -> some View {        DanmakuOverlay(
            items: model.danmakuItems,
            player: model.player,
            enabled: model.danmakuSupported,
            topInset: topInset,
            bottomInset: bottomInset
        )
        .clipped()
    }

    private var fillLayout: some View {
        ZStack {
            videoPane(fill: true)
                .modifier(FillEdgeBleed(fullscreen: model.isFullscreen))
                .zIndex(model.showPicture ? 10 : 0)
            LinearGradient(
                stops: [
                    .init(color: .black.opacity(topScrimOpacity), location: 0),
                    .init(color: .clear, location: 0.24),
                    .init(color: .clear, location: 0.6),
                    .init(color: .black.opacity(bottomScrimOpacity), location: 1),
                ],
                startPoint: .top,
                endPoint: .bottom
            )
            .modifier(FillEdgeBleed(fullscreen: model.isFullscreen))
            .opacity(model.controlsVisible ? 1 : 0)
            .allowsHitTesting(false)
            if !model.showPicture {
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
            // 弹幕放最上层：控制条、渐变和画面调节条都不再压暗白字。
            danmakuLayer(topInset: 56, bottomInset: overlayDanmakuBottom)
                .safeAreaPadding(.top, 0)
                .zIndex(100)
        }
    }

    private var regularLayout: some View {
        HStack(spacing: 0) {
            ZStack {
                videoPane(fill: true)
                    .zIndex(model.showPicture ? 10 : 0)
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
                if !model.showPicture {
                    VStack(spacing: 0) {
                        topBar
                        Spacer()
                        if model.controlsVisible {
                            controlsPanel.padding(.bottom, 12).transition(.opacity)
                        }
                    }
                }
                // 弹幕放最上层：控制条、渐变和画面调节条都不再压暗白字。
                danmakuLayer(topInset: 56, bottomInset: overlayDanmakuBottom)
                    .zIndex(100)
            }
            .frame(maxWidth: .infinity)
            .clipped()
            if model.app.fold.gapWidth > 0, model.app.fold.splitsVertically {
                Color.black.frame(width: model.app.fold.gapWidth)
            }
            if episodesOpen {
                sidePanel
                    .frame(width: 330)
                    .background(Palette.background)
            } else {
                episodeRail
            }
        }
        .ignoresSafeArea(edges: .horizontal)
    }

    private var episodeRail: some View {
        VStack(spacing: 14) {
            Button {
                withAnimation(Motion.soft) { episodesOpen = true }
            } label: {
                Image(systemName: "chevron.left")
                    .font(.system(size: 14, weight: .bold))
                    .foregroundStyle(Palette.textPrimary)
                    .frame(width: 32, height: 32)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityLabel("展开选集")
            Text("选集")
                .font(Typography.badge)
                .foregroundStyle(Palette.textSecondary)
            if model.drama.source == "hongguo" {
                favoriteButton
            }
            Spacer(minLength: 0)
        }
        .padding(.top, 16)
        .frame(width: 52)
        .frame(maxHeight: .infinity)
        .background(Palette.background)
    }

    private var favoriteButton: some View {
        Button {
            Task { await model.toggleFavorite() }
        } label: {
            Image(systemName: model.favorited ? "bookmark.fill" : "bookmark")
                .font(.system(size: 15, weight: .semibold))
                .foregroundStyle(model.favorited ? Palette.amber : Palette.textPrimary)
                .frame(width: 32, height: 32)
                .background(Circle().fill(Color.white.opacity(0.08)))
                .contentShape(Circle())
        }
        .buttonStyle(.plain)
        .disabled(model.favoriteBusy)
        .accessibilityLabel(model.favorited ? "取消收藏" : "收藏")
    }

    private func backAction() {
        if model.isFullscreen {
            toggleFullscreen()
        } else {
            onClose()
        }
    }

    private var topBar: some View {
        HStack(spacing: 6) {
            Button(action: backAction) {
                Image(systemName: "chevron.left")
                    .font(.system(size: 18, weight: .semibold))
                    .foregroundStyle(Palette.textPrimary)
                    .frame(width: 44, height: 44)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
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
                pipToggleButton
            }
            overflowMenu
        }
        .padding(.horizontal, 6)
        .padding(.vertical, 2)
    }

    private var pipToggleButton: some View {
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

    private var overflowMenu: some View {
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
            Button("画面设置", systemImage: "slider.horizontal.3") {
                livePictureAdjustments = model.pictureAdjustments
                withAnimation(Motion.quick) { model.showPicture = true }
            }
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

    private func videoPane(fill: Bool) -> some View {
        Group {
            if fill {
                videoContent
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else {
                videoContent
                    .aspectRatio(16.0 / 9.0, contentMode: .fit)
                    .frame(maxWidth: .infinity)
            }
        }
        .clipped()
    }

    private var videoContent: some View {
        ZStack {
            Color.black
            PlayerSurface(player: model.player, gravity: model.aspect.gravity) { layer in
                pip.attach(layer: layer)
            }
            if !model.showPicture {
                gestureLayer
            }
            if model.volumeHudVisible {
                VStack(spacing: 8) {
                    Image(systemName: model.volume <= 0.001 ? "speaker.slash.fill" : "speaker.wave.2.fill")
                        .font(.system(size: 24, weight: .semibold))
                        .foregroundStyle(Palette.textPrimary)
                    ProgressView(value: model.volume)
                        .tint(Palette.amber)
                        .frame(width: 160)
                    Text("\(Int(model.volume * 100))%")
                        .font(Typography.badge)
                        .foregroundStyle(Palette.textSecondary)
                }
                .padding(.horizontal, 18)
                .padding(.vertical, 14)
                .background(.ultraThinMaterial, in: RoundedRectangle(cornerRadius: 16, style: .continuous))
                .allowsHitTesting(false)
                .transition(.opacity)
            }
            if model.showPicture {
                PictureOverlay(
                    adjustments: $livePictureAdjustments,
                    aspect: model.aspect,
                    onAspect: { model.setAspect($0) },
                    qualityOptions: pictureQualityOptions,
                    quality: model.quality,
                    onQuality: { model.setQuality($0) },
                    onClose: {
                        withAnimation(Motion.quick) { model.showPicture = false }
                        model.endPicturePreview()
                    },
                    onCommit: { model.commitPictureAdjustments($0) }
                )
                .transition(.opacity.combined(with: .scale(scale: 0.98)))
            }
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
                #if os(iOS)
                .simultaneousGesture(
                    DragGesture(minimumDistance: 12)
                        .onChanged { value in
                            model.volumeDragMoved(value.translation.height, height: proxy.size.height)
                        }
                        .onEnded { _ in
                            model.volumeDragEnded()
                        }
                )
                #endif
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
        VStack(spacing: 14) {
            HStack(spacing: 10) {
                Button(action: backAction) {
                    Image(systemName: "chevron.left")
                        .font(.system(size: 15, weight: .semibold))
                        .foregroundStyle(Palette.textPrimary)
                        .frame(width: 36, height: 36)
                        .background(Circle().fill(Color.white.opacity(0.08)))
                        .contentShape(Circle())
                }
                .buttonStyle(.plain)
                .accessibilityLabel("返回")
                VStack(alignment: .leading, spacing: 1) {
                    Text(model.title)
                        .font(.system(.subheadline, weight: .semibold))
                        .foregroundStyle(Palette.textPrimary)
                        .lineLimit(1)
                    Text("第\(model.episodeNumber)集")
                        .font(Typography.badge)
                        .foregroundStyle(Palette.amber)
                }
                Spacer(minLength: 4)
                if pip.isPossible {
                    pipToggleButton
                }
                overflowMenu
            }
            .padding(.horizontal, Metrics.pagePadding)
            HStack(alignment: .center, spacing: 0) {
                Spacer(minLength: 0)
                TransportControls(
                    state: model.state,
                    canPrevious: false,
                    canNext: false,
                    onPrevious: {},
                    onNext: {},
                    onBack10: { model.skip(-10) },
                    onForward10: { model.skip(10) },
                    onToggle: { model.togglePlayPause() },
                    showsEpisodeSkip: false
                )
                Spacer(minLength: 0)
                VerticalGaugeSlider(
                    systemImage: model.volume <= 0.001 ? "speaker.slash.fill" : "speaker.wave.2.fill",
                    value: model.volume
                ) { value in
                    model.applyVolume(value)
                }
                .frame(width: 46)
            }
            .padding(.horizontal, 6)
            PlayerScrubber(position: model.position, duration: model.duration) { value in
                model.seek(to: value)
            }
            .padding(.horizontal, Metrics.pagePadding)
            pillRow
                .padding(.horizontal, Metrics.pagePadding)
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
                    livePictureAdjustments = model.pictureAdjustments
                    withAnimation(Motion.quick) { model.showPicture = true }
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
            HStack(spacing: 6) {
                Text("选集 · 共 \(model.episodes.count) 集")
                    .font(.system(.subheadline, weight: .bold))
                    .foregroundStyle(Palette.textPrimary)
                    .lineLimit(1)
                Spacer(minLength: 4)
                if model.drama.source == "hongguo" {
                    favoriteButton
                }
                Button {
                    withAnimation(Motion.soft) { episodesOpen = false }
                } label: {
                    Image(systemName: "chevron.right")
                        .font(.system(size: 13, weight: .bold))
                        .foregroundStyle(Palette.textPrimary)
                        .frame(width: 32, height: 32)
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityLabel("收起选集")
                Text("第\(model.episodeNumber)集")
                    .font(Typography.badge)
                    .foregroundStyle(Palette.amber)
            }
            if model.seasons.count >= 2 {
                SeasonStrip(seasons: model.seasons, currentID: model.drama.id) { entry in
                    model.openSeason(entry, episode: 1)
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
        #if os(macOS)
        var transaction = Transaction()
        transaction.disablesAnimations = true
        withTransaction(transaction) {
            model.isFullscreen.toggle()
        }
        #else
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
            if model.state == .paused || model.state == .failed || model.state == .ended {
                model.controlsVisible = true
            }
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

private struct VerticalGaugeSlider: View {
    let systemImage: String
    let value: Double
    let onChange: (Double) -> Void

    var body: some View {
        VStack(spacing: 7) {
            Image(systemName: systemImage)
                .font(.system(size: 13, weight: .semibold))
                .foregroundStyle(Palette.textPrimary)
            GeometryReader { proxy in
                let height = proxy.size.height
                let ratio = min(max(value, 0), 1)
                ZStack(alignment: .bottom) {
                    Capsule()
                        .fill(Color.white.opacity(0.18))
                        .frame(width: 5)
                    Capsule()
                        .fill(Color.white.opacity(0.92))
                        .frame(width: 5, height: max(height * ratio, 5))
                    Circle()
                        .fill(Color.white)
                        .frame(width: 15, height: 15)
                        .offset(y: 7.5 - height * ratio)
                }
                .frame(maxWidth: .infinity)
                .contentShape(Rectangle())
                .gesture(
                    DragGesture(minimumDistance: 0)
                        .onChanged { drag in
                            onChange(1 - min(max(drag.location.y / height, 0), 1))
                        }
                )
            }
            .frame(height: 168)
        }
    }
}

private struct FillEdgeBleed: ViewModifier {
    let fullscreen: Bool

    func body(content: Content) -> some View {
        #if os(macOS)
        if fullscreen {
            content
        } else {
            content.ignoresSafeArea(edges: [.horizontal, .bottom])
        }
        #else
        content.ignoresSafeArea()
        #endif
    }
}

func rectMismatch(_ current: CGRect, _ target: CGRect, tolerance: CGFloat = 1) -> Bool {
    abs(current.origin.x - target.origin.x) > tolerance
        || abs(current.origin.y - target.origin.y) > tolerance
        || abs(current.width - target.width) > tolerance
        || abs(current.height - target.height) > tolerance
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
enum MacPlaybackChrome {
    private struct Snapshot {
        var titleVisibility: NSWindow.TitleVisibility
        var transparent: Bool
        var separator: NSTitlebarSeparatorStyle
        var toolbarVisible: Bool
        var fullSize: Bool
    }

    private static var requestedFullscreen: Bool?
    private static var snapshot: Snapshot?
    private static var adjustingUntil = Date.distantPast
    private static var fullscreenObservers: [NSObjectProtocol] = []
    private static weak var observedWindow: NSWindow?

    static var isAdjustingChrome: Bool { Date() < adjustingUntil }

    static func beginChromeAdjustment() {
        adjustingUntil = Date().addingTimeInterval(1.3)
    }

    static func sync(videoFullscreen: Bool) {
        beginChromeAdjustment()
        guard let window = NSApp.keyWindow ?? NSApp.mainWindow else { return }
        watch(window)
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
        let settled = window.styleMask.contains(.fullScreen) == videoFullscreen
        if videoFullscreen {
            window.titleVisibility = .hidden
            window.titlebarAppearsTransparent = true
            window.titlebarSeparatorStyle = .none
            window.toolbar?.isVisible = false
            guard settled else { return }
            window.styleMask.insert(.fullSizeContentView)
            alignContent(window, fullscreen: true)
        } else if let saved = snapshot {
            window.titleVisibility = saved.titleVisibility
            window.titlebarAppearsTransparent = saved.transparent
            window.titlebarSeparatorStyle = saved.separator
            window.toolbar?.isVisible = saved.toolbarVisible
            guard settled else { return }
            if saved.fullSize {
                window.styleMask.insert(.fullSizeContentView)
            } else {
                window.styleMask.remove(.fullSizeContentView)
            }
            alignContent(window, fullscreen: false)
            snapshot = nil
        } else if settled {
            alignContent(window, fullscreen: false)
        }
    }

    private static func watch(_ window: NSWindow) {
        guard observedWindow !== window else { return }
        for observer in fullscreenObservers {
            NotificationCenter.default.removeObserver(observer)
        }
        fullscreenObservers.removeAll()
        observedWindow = window
        let names = [
            NSWindow.didEnterFullScreenNotification,
            NSWindow.didExitFullScreenNotification,
        ]
        fullscreenObservers = names.map { name in
            NotificationCenter.default.addObserver(forName: name, object: window, queue: .main) { _ in
                MainActor.assumeIsolated {
                    MacPlaybackChrome.finishFullscreenTransition()
                }
            }
        }
    }

    private static func finishFullscreenTransition() {
        guard let window = observedWindow ?? NSApp.keyWindow ?? NSApp.mainWindow else { return }
        let requested = requestedFullscreen ?? window.styleMask.contains(.fullScreen)
        reapply(videoFullscreen: requested, to: window)
    }

    private static func alignContent(_ window: NSWindow, fullscreen: Bool) {
        guard let content = window.contentView, let frameView = content.superview else { return }
        let target: CGRect
        if fullscreen || window.styleMask.contains(.fullSizeContentView) {
            target = frameView.bounds
        } else {
            let layout = window.contentLayoutRect
            target = CGRect(x: 0, y: 0, width: frameView.bounds.width, height: max(layout.height, 1))
        }
        if rectMismatch(content.frame, target) {
            content.frame = target
        }
        content.needsLayout = true
        content.layoutSubtreeIfNeeded()
    }
}

private struct MacPlaybackKeys: NSViewRepresentable {
    var enabled: Bool
    var onToggle: () -> Void
    var onBack: () -> Void
    var onForward: () -> Void

    func makeNSView(context: Context) -> NSView {
        let view = NSView(frame: .zero)
        context.coordinator.attach(to: view)
        return view
    }

    func updateNSView(_ view: NSView, context: Context) {
        context.coordinator.enabled = enabled
        context.coordinator.onToggle = onToggle
        context.coordinator.onBack = onBack
        context.coordinator.onForward = onForward
        context.coordinator.host = view
    }

    func makeCoordinator() -> Coordinator {
        Coordinator(enabled: enabled, onToggle: onToggle, onBack: onBack, onForward: onForward)
    }

    final class Coordinator {
        var enabled: Bool
        var onToggle: () -> Void
        var onBack: () -> Void
        var onForward: () -> Void
        weak var host: NSView?
        private var monitor: Any?

        init(enabled: Bool, onToggle: @escaping () -> Void, onBack: @escaping () -> Void, onForward: @escaping () -> Void) {
            self.enabled = enabled
            self.onToggle = onToggle
            self.onBack = onBack
            self.onForward = onForward
        }

        func attach(to view: NSView) {
            host = view
            guard monitor == nil else { return }
            monitor = NSEvent.addLocalMonitorForEvents(matching: .keyDown) { [weak self] event in
                guard let self else { return event }
                return self.handle(event)
            }
        }

        deinit {
            if let monitor {
                NSEvent.removeMonitor(monitor)
            }
        }

        private func handle(_ event: NSEvent) -> NSEvent? {
            guard enabled, let host, event.window === host.window, event.window?.isKeyWindow == true else { return event }
            if event.window?.attachedSheet != nil { return event }
            if event.window?.firstResponder is NSTextView { return event }
            let modifiers = event.modifierFlags.intersection(.deviceIndependentFlagsMask)
            if !modifiers.subtracting([.shift, .capsLock, .numericPad, .function]).isEmpty { return event }
            switch event.specialKey {
            case .leftArrow:
                onBack()
                return nil
            case .rightArrow:
                onForward()
                return nil
            default:
                break
            }
            guard event.charactersIgnoringModifiers == " ", !event.isARepeat else { return event }
            onToggle()
            return nil
        }
    }
}
#endif

