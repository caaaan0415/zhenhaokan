import SwiftUI

struct LibraryView: View {
    @Environment(AppModel.self) private var app
    @State private var model = LibraryModel()

    private var items: [Drama] { model.items(app: app) }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 16) {
                header
                SegmentedTabs(
                    titles: LibraryModel.Segment.allCases.map(\.title),
                    selection: Binding(
                        get: { model.segment.rawValue },
                        set: { value in
                            guard let segment = LibraryModel.Segment(rawValue: value) else { return }
                            Task { await model.select(segment, app: app) }
                        }
                    )
                )
                if model.segment == .history, let continueEntry = app.continueWatching {
                    continueCard(continueEntry)
                }
                content
            }
            .padding(.horizontal, Metrics.pagePadding)
            .padding(.top, 8)
            .padding(.bottom, 120)
            .frame(maxWidth: .infinity, alignment: .leading)
        }
        .refreshable { await model.load(app: app, force: true) }
        .onChange(of: app.account.loggedIn) { _, loggedIn in
            guard loggedIn else { return }
            Task { await model.load(app: app, force: true) }
        }
        .appPage()
        .onAppear {
            Task { await model.load(app: app, force: true) }
        }
    }

    private var header: some View {
        HStack(alignment: .center) {
            Text("我的")
                .font(.system(size: 34, weight: .black))
                .foregroundStyle(Palette.textPrimary)
            Spacer()
            Button {
                Task { await model.load(app: app, force: true) }
            } label: {
                Group {
                    if model.syncing || model.loading {
                        ProgressView().controlSize(.small).tint(Palette.textPrimary)
                    } else {
                        Image(systemName: "arrow.clockwise")
                            .font(.system(size: 16, weight: .semibold))
                    }
                }
                .foregroundStyle(Palette.textPrimary)
                .frame(width: 40, height: 40)
                .background(Circle().fill(.ultraThinMaterial))
                .overlay(Circle().strokeBorder(Color.white.opacity(0.12), lineWidth: 0.6))
            }
            .buttonStyle(.plain)
            .disabled(model.syncing || model.loading)
            .accessibilityLabel("刷新")
            Button {
                app.settingsSheet = true
            } label: {
                Image(systemName: "gearshape")
                    .font(.system(size: 18, weight: .semibold))
                    .foregroundStyle(Palette.textPrimary)
                    .frame(width: 40, height: 40)
                    .background(Circle().fill(.ultraThinMaterial))
                    .overlay(Circle().strokeBorder(Color.white.opacity(0.12), lineWidth: 0.6))
            }
            .buttonStyle(.plain)
            .accessibilityLabel("设置")
        }
    }

    private func continueCard(_ entry: WatchEntry) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            SectionHeader(title: "继续观看", actionTitle: "查看全部") {
                Task { await model.select(.history, app: app) }
            }
            Button {
                app.play(entry.drama, episode: entry.episode, position: entry.position)
            } label: {
                ZStack(alignment: .bottomLeading) {
                    CoverImage(drama: entry.drama, maxPixel: 900)
                    LinearGradient(colors: [.clear, .black.opacity(0.85)], startPoint: .center, endPoint: .bottom)
                    VStack(alignment: .leading, spacing: 6) {
                        Text(entry.drama.title)
                            .font(.system(.headline, weight: .bold))
                            .foregroundStyle(Palette.textPrimary)
                            .lineLimit(1)
                        Text("看到第\(entry.episode)集" + (entry.remainingLabel.isEmpty ? "" : " · 剩余 \(entry.remainingLabel)"))
                            .font(Typography.caption)
                            .foregroundStyle(Palette.textSecondary)
                        AmberProgressBar(progress: entry.progress, height: 4)
                            .frame(maxWidth: 240)
                    }
                    .padding(14)
                }
                .frame(maxWidth: .infinity)
                .frame(height: 150)
                .clipped()
                .contentShape(RoundedRectangle(cornerRadius: Metrics.cardRadius, style: .continuous))
                .clipShape(RoundedRectangle(cornerRadius: Metrics.cardRadius, style: .continuous))
            }
            .buttonStyle(.plain)
        }
    }

    @ViewBuilder
    private var content: some View {
        if model.segment.needsLogin && !app.account.loggedIn && items.isEmpty {
            EmptyStateView(
                icon: "person.crop.circle.badge.exclamationmark",
                title: "登录后查看\(model.segment.title)",
                message: "收藏、点赞、预约和云端历史需要红果账号。",
                actionTitle: "登录红果",
                action: { app.accountSheet = true }
            )
        } else if model.loading && items.isEmpty {
            LoadingBlock(height: 160)
        } else if let error = model.error {
            ErrorStateView(message: error) { Task { await model.load(app: app) } }
        } else if items.isEmpty {
            EmptyStateView(
                icon: model.segment == .history ? "clock" : "tray",
                title: "暂无\(model.segment.title)",
                message: emptyMessage
            )
        } else {
            LazyVGrid(
                columns: [GridItem(.adaptive(minimum: 160), spacing: Metrics.gridGap)],
                spacing: Metrics.gridGap
            ) {
                ForEach(items) { drama in
                    let entry = model.entry(for: drama, app: app)
                    let newEpisodes = model.segment == .chasing ? model.chaseNewEpisodes(for: drama, app: app) : 0
                    ZStack(alignment: .topTrailing) {
                        PosterArtwork(drama: drama, progress: entry?.progress)
                        if newEpisodes > 0 {
                            Text("\(newEpisodes)集更新")
                                .font(Typography.badge)
                                .foregroundStyle(Palette.amber)
                                .padding(.horizontal, 8)
                                .padding(.vertical, 4)
                                .background(Capsule().fill(Palette.amber.opacity(0.22)))
                                .padding(6)
                        }
                    }
                    .contentShape(Rectangle())
                    .onTapGesture {
                        if model.segment == .chasing {
                            app.library.markChaseSeen(dramaID: drama.id)
                            app.touchLibrary()
                        }
                        app.play(drama, episode: entry?.episode, position: entry?.position)
                    }
                    .contextMenu {
                            SourceMenuContent(
                                drama: drama,
                                episode: entry?.episode,
                                position: entry?.position
                            )
                            Divider()
                            Button(role: .destructive) {
                                Task { await model.remove(drama, from: model.segment, app: app) }
                            } label: {
                                Label(
                                    model.segment == .history ? "从历史移除" : "取消\(model.segment.title)",
                                    systemImage: "trash"
                                )
                            }
                        } preview: {
                            PosterPreviewCard(drama: drama)
                        }
                        .onAppear {
                            if drama.id == items.last?.id {
                                Task { await model.loadMore(app: app) }
                            }
                        }
                }
            }
            if model.loadingMore {
                ProgressView().tint(Palette.amber).padding(.vertical, 12)
            }
        }
    }

    private var emptyMessage: String? {
        if model.segment == .history {
            return "看过的剧集会出现在这里。"
        }
        if model.segment == .favorites, !app.channelsUnlocked, !app.library.favorites.isEmpty {
            return "其他片源的收藏已记录，解锁频道后显示。"
        }
        return nil
    }
}
