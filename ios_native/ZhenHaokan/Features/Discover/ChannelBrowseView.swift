import Foundation
import SwiftUI

@MainActor
@Observable
final class ChannelBrowseModel {
    var sourceID = ""
    var categories: [CoreCategory] = [CoreCategory(id: "", name: "全部")]
    var category = ""
    var items: [Drama] = []
    var page = 0
    var hasMore = true
    var loading = false
    var loadingMore = false
    var error: String?
    var warning = ""
    var localSearch = false
    var index = 0

    private var generation = 0
    private var categoriesLoaded = false

    nonisolated init() {}

    func load(source: String, app: AppModel, force: Bool = false) async {
        generation += 1
        let current = generation
        if sourceID != source {
            sourceID = source
            category = ""
            items = []
            page = 0
            hasMore = true
            categories = Self.defaultCategories(source)
            categoriesLoaded = false
            index = 0
        }
        loading = items.isEmpty
        error = nil
        if !force, items.isEmpty,
           let cached = try? await app.api.cached(source: source, category: category),
           !cached.items.isEmpty {
            guard current == generation else { return }
            let cachedItems = cached.items
            items = category.isEmpty && cached.page <= 1 ? cachedItems.shuffled() : cachedItems
            page = cached.page
            hasMore = cached.hasMore
            loading = false
        }
        if !categoriesLoaded {
            if let loaded = try? await app.api.categories(source: source), loaded.count > 1 {
                guard current == generation else { return }
                categories = loaded
                categoriesLoaded = true
            }
        }
        do {
            let result = try await app.api.catalog(source: source, page: 1, category: category, force: force)
            guard current == generation else { return }
            let fresh = result.items
            if category.isEmpty, result.page <= 1 {
                items = fresh.shuffled()
            } else {
                items = fresh
            }
            page = result.page
            hasMore = result.hasMore
            warning = result.warning
            localSearch = result.localSearch
            index = 0
            loadingMore = false
        } catch {
            guard current == generation else { return }
            if items.isEmpty {
                self.error = error.localizedDescription
            }
        }
        loading = false
    }

    func loadMore(app: AppModel) async {
        guard !sourceID.isEmpty, !loading, !loadingMore, hasMore, !items.isEmpty else { return }
        loadingMore = true
        let next = max(page, 1) + 1
        do {
            let result = try await app.api.catalog(source: sourceID, page: next, category: category)
            let existing = Set(items.map(\.id))
            items.append(contentsOf: result.items.filter { !existing.contains($0.id) })
            page = result.page
            hasMore = result.hasMore
        } catch {
            hasMore = false
        }
        loadingMore = false
    }

    func select(_ categoryID: String, app: AppModel) async {
        guard category != categoryID else { return }
        category = categoryID
        items = []
        page = 0
        hasMore = true
        error = nil
        loading = true
        index = 0
        await load(source: sourceID, app: app)
    }

    func retry(app: AppModel) async {
        items = []
        page = 0
        hasMore = true
        await load(source: sourceID, app: app, force: true)
    }

    private static func defaultCategories(_ source: String) -> [CoreCategory] {
        if source == "huangju" {
            return [CoreCategory(id: "", name: "热门"), CoreCategory(id: "@new", name: "最新")]
        }
        return [CoreCategory(id: "", name: "全部")]
    }
}

struct ChannelBrowseView: View {
    let channel: SourceChannel
    @Environment(AppModel.self) private var app
    @State private var model = ChannelBrowseModel()
    @State private var scrolledID: String?
    @State private var pagerWidth: CGFloat = 0

    private var heroItems: [Drama] {
        Array(model.items.prefix(10))
    }

    var body: some View {
        GeometryReader { proxy in
            ZStack(alignment: .top) {
                ScrollView(.vertical) {
                    VStack(spacing: 0) {
                        heroPager(proxy)
                        content
                    }
                }
                .scrollIndicators(.hidden)
                .ignoresSafeArea(edges: [.top, .bottom])
                .refreshable {
                    await model.load(source: channel.sourceID, app: app, force: true)
                }
                header
            }
        }
        .background(AppBackground())
        .id(channel.sourceID)
        .task(id: channel.sourceID) {
            await model.load(source: channel.sourceID, app: app)
        }
        .onChange(of: model.category) { _, _ in
            scrolledID = nil
        }
    }

    private var header: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 8) {
                ChannelSwitcher()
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
            if model.categories.count > 1 {
                ScrollView(.horizontal) {
                    HStack(spacing: 8) {
                        ForEach(model.categories) { category in
                            let selected = model.category == category.id
                            Button {
                                Task { await model.select(category.id, app: app) }
                            } label: {
                                Text(category.name)
                                    .font(.system(.caption, weight: .semibold))
                                    .foregroundStyle(selected ? Palette.background : Palette.textSecondary)
                                    .padding(.horizontal, 12)
                                    .frame(height: 28)
                                    .background(
                                        Capsule().fill(selected ? Palette.amber : Color.white.opacity(0.08))
                                    )
                            }
                            .buttonStyle(.plain)
                        }
                    }
                    .padding(.vertical, 2)
                }
                .scrollIndicators(.hidden)
            }
        }
        .padding(.horizontal, Metrics.pagePadding)
        .padding(.top, 2)
        .padding(.bottom, 8)
        .background(
            LinearGradient(
                colors: [.black.opacity(0.55), .black.opacity(0.2), .clear],
                startPoint: .top,
                endPoint: .bottom
            )
            .ignoresSafeArea(edges: .top)
        )
        .safeAreaPadding(.top, 2)
    }

    private func pageWidth(_ fallback: CGFloat) -> CGFloat {
        pagerWidth > 0 ? pagerWidth : fallback
    }

    private func heroPager(_ proxy: GeometryProxy) -> some View {
        let height = proxy.size.height + proxy.safeAreaInsets.top + proxy.safeAreaInsets.bottom
        return GeometryReader { pager in
            ScrollView(.horizontal) {
                LazyHStack(spacing: 0) {
                    if heroItems.isEmpty {
                        placeholderHero(width: pageWidth(pager.size.width), height: height)
                    } else {
                        ForEach(heroItems) { drama in
                            ChannelHeroPage(
                                drama: drama,
                                active: heroItems.indices.contains(model.index)
                                    && heroItems[model.index].id == drama.id,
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
                guard let anchor = heroItems.indices.contains(model.index)
                    ? heroItems[model.index].id : scrolledID else { return }
                scrolledID = nil
                Task { @MainActor in
                    try? await Task.sleep(for: .milliseconds(50))
                    scrolledID = anchor
                }
            }
            .onChange(of: scrolledID) { _, value in
                guard let value, let index = heroItems.firstIndex(where: { $0.id == value }) else { return }
                model.index = index
                if index >= heroItems.count - 2, model.hasMore {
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
                    Text("正在加载\(channel.title)")
                        .font(Typography.caption)
                        .foregroundStyle(Palette.textSecondary)
                } else if let error = model.error {
                    Text(error)
                        .font(Typography.body)
                        .foregroundStyle(Palette.textSecondary)
                        .multilineTextAlignment(.center)
                        .padding(.horizontal, 32)
                    GlassCapsuleButton(title: "重试", systemImage: "arrow.clockwise", prominent: true) {
                        Task { await model.retry(app: app) }
                    }
                } else {
                    Text("暂无内容")
                        .font(Typography.body)
                        .foregroundStyle(Palette.textSecondary)
                }
            }
        }
        .frame(width: width, height: height)
    }

    private var content: some View {
        VStack(alignment: .leading, spacing: 12) {
            SectionHeader(title: model.category.isEmpty ? "全部剧集" : "\(categoryTitle)剧集")
            LazyVGrid(
                columns: [GridItem(.adaptive(minimum: 160), spacing: Metrics.gridGap)],
                spacing: Metrics.gridGap
            ) {
                ForEach(model.items) { drama in
                    PosterArtwork(
                        drama: drama,
                        progress: app.library.entry(for: drama.id)?.progress
                    )
                    .contentShape(Rectangle())
                    .onTapGesture { app.play(drama) }
                    .contextMenu {
                        SourceMenuContent(drama: drama)
                        Divider()
                        Button {
                            app.detailDrama = drama
                        } label: {
                            Label("详情", systemImage: "info.circle")
                        }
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
                    .padding(.vertical, 14)
            } else if !model.hasMore, !model.items.isEmpty {
                Text("已经到底了")
                    .font(Typography.badge)
                    .foregroundStyle(Palette.textTertiary)
                    .frame(maxWidth: .infinity)
                    .padding(.vertical, 14)
            }
            if !model.warning.isEmpty {
                Text(model.warning)
                    .font(Typography.badge)
                    .foregroundStyle(Palette.textTertiary)
            }
        }
        .padding(.horizontal, Metrics.pagePadding)
        .padding(.top, 20)
        .padding(.bottom, 130)
    }

    private var categoryTitle: String {
        model.categories.first { $0.id == model.category }?.name ?? ""
    }
}
