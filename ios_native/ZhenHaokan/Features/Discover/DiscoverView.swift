import SwiftUI

struct DiscoverView: View {
    @Environment(AppModel.self) private var app
    @Environment(\.horizontalSizeClass) private var horizontalSize
    @Environment(\.verticalSizeClass) private var verticalSize
    @State private var model = DiscoverModel()
    @State private var scrolledID: String?
    @State private var pagerWidth: CGFloat = 0

    var body: some View {
        if app.currentChannel == .hongguo {
            hongguoBody
        } else {
            ChannelBrowseView(channel: app.currentChannel)
        }
    }

    private var hongguoBody: some View {
        GeometryReader { proxy in
            if horizontalSize == .regular, verticalSize == .regular, app.fold.isFoldable {
                splitLayout(proxy)
            } else {
                standardLayout(proxy)
            }
        }
        .background(AppBackground())
        .environment(model)
        .task {
            if model.items.isEmpty { await model.load(app: app) }
        }
    }

    private func standardLayout(_ proxy: GeometryProxy) -> some View {
        ZStack(alignment: .top) {
            ScrollView(.vertical) {
                VStack(spacing: 0) {
                    heroPager(proxy)
                    recommendations
                }
            }
            .scrollIndicators(.hidden)
            .ignoresSafeArea(edges: [.top, .bottom])
            .refreshable { await model.load(app: app, force: true) }
            header
        }
    }

    private func splitLayout(_ proxy: GeometryProxy) -> some View {
        ZStack(alignment: .top) {
            HStack(spacing: 0) {
                heroPager(proxy, height: proxy.size.height + proxy.safeAreaInsets.top + proxy.safeAreaInsets.bottom, minimal: true)
                sidePanel
                    .frame(width: proxy.size.width * 0.42)
            }
            .ignoresSafeArea(edges: [.top, .bottom])
            header
        }
    }

    private func pageWidth(_ fallback: CGFloat) -> CGFloat {
        pagerWidth > 0 ? pagerWidth : fallback
    }

    private var currentDrama: Drama? {
        guard model.items.indices.contains(model.index) else { return model.items.first }
        return model.items[model.index]
    }

    private var sidePanel: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 14) {
                if let drama = currentDrama {
                    Text(drama.title)
                        .font(.system(size: 28, weight: .black))
                        .foregroundStyle(Palette.textPrimary)
                        .lineLimit(2)
                    HStack(spacing: 6) {
                        TagChip(text: SourceName.short(drama.source), tint: Palette.amber)
                        TagChip(text: drama.episodeLabel)
                        if !drama.releaseStatus.isEmpty, drama.releaseStatus != "unknown" {
                            TagChip(text: drama.releaseLabel)
                        }
                    }
                    if !drama.tags.isEmpty {
                        HStack(spacing: 6) {
                            ForEach(drama.tags.prefix(3), id: \.self) { tag in
                                TagChip(text: tag)
                            }
                        }
                    }
                    Text(drama.detail)
                        .font(Typography.body)
                        .foregroundStyle(Palette.textSecondary)
                        .lineLimit(5)
                    HStack(spacing: 10) {
                        GlassCapsuleButton(
                            title: app.library.entry(for: drama.id).map { "继续观看 · 第\($0.episode)集" } ?? "开始观看",
                            systemImage: "play.fill",
                            prominent: true
                        ) { app.play(drama) }
                        GlassCapsuleButton(title: "详情") { app.detailDrama = drama }
                    }
                    HStack(spacing: 10) {
                        GlassCircleButton(
                            systemImage: model.liked.contains(drama.id) ? "hand.thumbsup.fill" : "hand.thumbsup",
                            label: "点赞",
                            selected: model.liked.contains(drama.id)
                        ) { Task { await model.toggle("likes", drama: drama, app: app) } }
                        GlassCircleButton(
                            systemImage: model.favorited.contains(drama.id) ? "bookmark.fill" : "bookmark",
                            label: "收藏",
                            selected: model.favorited.contains(drama.id)
                        ) { Task { await model.toggle("favorites", drama: drama, app: app) } }
                        ShareLink(item: "\(drama.title) · \(drama.episodeLabel)") {
                            VStack(spacing: 4) {
                                Image(systemName: "square.and.arrow.up")
                                    .font(.system(size: 19, weight: .semibold))
                                    .foregroundStyle(Palette.textPrimary)
                                    .frame(width: 44, height: 44)
                                    .background(Circle().fill(.ultraThinMaterial))
                                Text("分享").font(Typography.badge).foregroundStyle(Palette.textSecondary)
                            }
                        }
                    }
                    Divider().overlay(Palette.separator)
                    Text("片源")
                        .font(Typography.caption)
                        .foregroundStyle(Palette.textSecondary)
                    ForEach(SourceSwitcher.selections(for: drama, app: app)) { selection in
                        Button {
                            Task {
                                await app.switchSource(
                                    for: drama,
                                    to: selection.group,
                                    episode: app.library.entry(for: drama.id)?.episode,
                                    position: app.library.entry(for: drama.id)?.position
                                )
                            }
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
                    Divider().overlay(Palette.separator)
                    SectionHeader(title: "为你推荐")
                }
                LazyVGrid(columns: [GridItem(.adaptive(minimum: 160), spacing: Metrics.gridGap)], spacing: Metrics.gridGap) {
                    ForEach(model.items) { drama in
                        PosterArtwork(drama: drama, progress: model.progress(for: drama, app: app))
                            .contentShape(Rectangle())
                            .onTapGesture { app.play(drama) }
                            .contextMenu {
                                SourceMenuContent(drama: drama)
                            } preview: {
                                PosterPreviewCard(drama: drama)
                            }
                    }
                }
            }
            .padding(.leading, Metrics.pagePadding)
            .padding(.trailing, app.fold.isFoldable ? 104 : Metrics.pagePadding)
            .padding(.top, 64)
            .padding(.bottom, 60)
        }
        .ignoresSafeArea(edges: .bottom)
    }

    private var header: some View {
        HStack(spacing: 8) {
            ChannelSwitcher()
            Spacer(minLength: 4)
            SegmentedTabs(
                titles: DiscoverModel.Genre.allCases.map(\.title),
                selection: Binding(
                    get: { DiscoverModel.Genre.allCases.firstIndex(of: model.genre) ?? 0 },
                    set: { value in
                        let genre = DiscoverModel.Genre.allCases[value]
                        Task { await model.select(genre: genre, app: app) }
                    }
                )
            )
            Spacer(minLength: 4)
            Button {
                app.searchSheet = true
            } label: {
                Image(systemName: "magnifyingglass")
                    .font(.system(size: 16, weight: .semibold))
                    .foregroundStyle(Palette.textPrimary)
                    .frame(width: 38, height: 38)
                    .background(Circle().fill(.ultraThinMaterial))
                    .overlay(Circle().strokeBorder(Color.white.opacity(0.12), lineWidth: 0.6))
            }
            .buttonStyle(.plain)
            .accessibilityLabel("搜索")
        }
        .padding(.horizontal, Metrics.pagePadding)
        .padding(.top, 2)
        .padding(.bottom, 6)
        .background(
            LinearGradient(
                colors: [.black.opacity(0.5), .black.opacity(0.18), .clear],
                startPoint: .top,
                endPoint: .bottom
            )
            .ignoresSafeArea(edges: .top)
        )
        .safeAreaPadding(.top, 2)
    }

    private func heroPager(_ proxy: GeometryProxy, height fixedHeight: CGFloat? = nil, minimal: Bool = false) -> some View {
        let height = fixedHeight ?? (proxy.size.height + proxy.safeAreaInsets.top + proxy.safeAreaInsets.bottom)
        return GeometryReader { pager in
            ScrollView(.horizontal) {
                LazyHStack(spacing: 0) {
                    if model.items.isEmpty {
                        placeholderHero(width: pageWidth(pager.size.width), height: height)
                    } else {
                        ForEach(Array(model.items.enumerated()), id: \.element.id) { index, drama in
                            HeroPage(
                                drama: drama,
                                index: index,
                                current: index == model.index,
                                minimal: minimal,
                                onOpenDetail: { app.detailDrama = drama }
                            )
                            .frame(width: pageWidth(pager.size.width), height: height)
                            .id(drama.id)
                        }
                    }
                }
                .scrollTargetLayout()
            }
            .scrollIndicators(.hidden)
            .scrollTargetBehavior(.paging)
            .scrollPosition(id: $scrolledID)
            .onGeometryChange(for: CGFloat.self) { proxy in
                proxy.size.width
            } action: { value in
                guard value > 0, abs(value - pagerWidth) > 0.5 else { return }
                pagerWidth = value
                guard let anchor = model.items.indices.contains(model.index)
                    ? model.items[model.index].id : scrolledID else { return }
                scrolledID = nil
                Task { @MainActor in
                    try? await Task.sleep(for: .milliseconds(50))
                    scrolledID = anchor
                }
            }
            .onChange(of: scrolledID) { _, value in
                guard let value, let index = model.items.firstIndex(where: { $0.id == value }) else { return }
                model.index = index
                if let drama = model.items.first(where: { $0.id == value }) {
                    app.prefetchSourceMatches(for: drama)
                }
                if index >= model.items.count - 3 {
                    Task { await model.loadMore(app: app) }
                }
            }
        }
        .frame(height: height)
        .clipped()
        .backgroundExtensionEffect(isEnabled: false)
    }

    private func placeholderHero(width: CGFloat, height: CGFloat) -> some View {
        ZStack {
            LinearGradient(
                colors: [Palette.surfaceRaised, Palette.background],
                startPoint: .topLeading,
                endPoint: .bottomTrailing
            )
            VStack(spacing: 14) {
                if model.loading {
                    ProgressView().tint(Palette.amber)
                    Text("正在加载推荐")
                        .font(Typography.caption)
                        .foregroundStyle(Palette.textSecondary)
                } else if let error = model.error {
                    Text(error)
                        .font(Typography.body)
                        .foregroundStyle(Palette.textSecondary)
                        .multilineTextAlignment(.center)
                        .padding(.horizontal, 32)
                    GlassCapsuleButton(title: "重试", systemImage: "arrow.clockwise", prominent: true) {
                        Task { await model.load(app: app) }
                    }
                } else {
                    Text("暂无推荐内容")
                        .font(Typography.body)
                        .foregroundStyle(Palette.textSecondary)
                }
            }
        }
        .frame(width: width, height: height)
    }

    private var recommendations: some View {
        VStack(alignment: .leading, spacing: 12) {
            SectionHeader(title: "为你推荐")
            LazyVGrid(
                columns: [GridItem(.adaptive(minimum: 160), spacing: Metrics.gridGap)],
                spacing: Metrics.gridGap
            ) {
                ForEach(model.items) { drama in
                    PosterArtwork(drama: drama, progress: model.progress(for: drama, app: app))
                        .contentShape(Rectangle())
                        .onTapGesture { app.play(drama) }
                        .contextMenu {
                            SourceMenuContent(drama: drama)
                        } preview: {
                            PosterPreviewCard(drama: drama)
                        }
                        .onAppear {
                            if drama.id == model.items.last?.id {
                                Task { await model.loadMore(app: app) }
                            }
                        }
                }
            }
            if model.loadingMore {
                ProgressView()
                    .tint(Palette.amber)
                    .frame(maxWidth: .infinity)
                    .padding(.vertical, 12)
            }
        }
        .padding(.horizontal, Metrics.pagePadding)
        .padding(.top, 22)
        .padding(.bottom, 130)
    }
}
