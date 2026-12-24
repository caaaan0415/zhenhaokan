import SwiftUI

struct SeasonStrip: View {
    let seasons: [SeasonEntry]
    let currentID: String
    let onSelect: (SeasonEntry) -> Void

    var body: some View {
        ScrollView(.horizontal) {
            HStack(spacing: 8) {
                ForEach(seasons) { season in
                    let selected = season.drama.id == currentID
                    Button {
                        onSelect(season)
                    } label: {
                        Text(season.label)
                            .font(.system(size: 13, weight: .semibold))
                            .foregroundStyle(selected ? Palette.amber : (season.playable ? Palette.textPrimary : Palette.textSecondary))
                            .padding(.horizontal, 12)
                            .frame(height: 32)
                            .background(
                                Capsule().fill(selected ? Palette.amber.opacity(0.22) : Color.white.opacity(0.06))
                            )
                    }
                    .buttonStyle(.plain)
                    .disabled(selected || !season.playable)
                }
            }
        }
        .scrollIndicators(.hidden)
        .frame(height: 36)
    }
}

struct ChaseToggleButton: View {
    @Bindable var model: PlayerModel
    var compact = false

    private var chasing: Bool {
        _ = model.app.libraryRevision
        return model.app.library.isChasing(dramaID: model.drama.id)
    }

    var body: some View {
        if model.drama.canChase {
            Button {
                let drama = model.drama
                let added = model.app.library.toggleChase(
                    drama,
                    episodes: model.detail?.episodes.count ?? drama.episodes
                )
                model.app.touchLibrary()
                model.app.toast.show(added ? "已追更，新集数会出现在 我的 › 追更" : "已取消追更", style: .success)
                Task {
                    if drama.source == "hongguo", model.app.account.loggedIn {
                        try? await model.app.api.hongguoCommand(
                            kind: "favorites",
                            command: added ? "add" : "remove",
                            drama: drama
                        )
                    }
                    await model.app.syncChaseShelf()
                }
            } label: {
                Image(systemName: chasing ? "bell.badge.fill" : "bell.badge")
                    .font(.system(size: compact ? 15 : 16, weight: .semibold))
                    .foregroundStyle(chasing ? Palette.amber : Palette.textPrimary)
                    .frame(width: compact ? 32 : 36, height: compact ? 32 : 36)
                    .background {
                        if compact {
                            Circle().fill(Color.white.opacity(0.08))
                        }
                    }
            }
            .buttonStyle(.plain)
            .accessibilityLabel(chasing ? "取消追更" : "追更")
        }
    }
}

struct EpisodeSheet: View {
    @Bindable var model: PlayerModel
    var onDetail: (() -> Void)? = nil
    @State private var descending = false

    private var sorted: [Episode] {
        descending ? model.episodes.reversed() : model.episodes
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            HStack {
                VStack(alignment: .leading, spacing: 3) {
                    Text("选集 · 共 \(model.episodes.count) 集")
                        .font(.system(.headline, weight: .bold))
                        .foregroundStyle(Palette.textPrimary)
                    Text("第\(model.episodeNumber)集")
                        .font(Typography.caption)
                        .foregroundStyle(Palette.textSecondary)
                }
                Spacer()
                Button {
                    Task { await model.toggleFavorite() }
                } label: {
                    Image(systemName: model.favorited ? "bookmark.fill" : "bookmark")
                        .font(.system(size: 16, weight: .semibold))
                        .foregroundStyle(model.favorited ? Palette.amber : Palette.textPrimary)
                        .frame(width: 36, height: 36)
                }
                .buttonStyle(.plain)
                .disabled(model.favoriteBusy)
                .accessibilityLabel(model.favorited ? "取消收藏" : "收藏")
                ChaseToggleButton(model: model)
                if let onDetail {
                    Button(action: onDetail) {
                        Image(systemName: "info.circle")
                            .font(.system(size: 16, weight: .semibold))
                            .foregroundStyle(Palette.textPrimary)
                            .frame(width: 36, height: 36)
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel("剧集详情")
                    Button(action: { model.downloadCurrent() }) {
                        Image(systemName: "arrow.down.circle")
                            .font(.system(size: 16, weight: .semibold))
                            .foregroundStyle(Palette.textPrimary)
                            .frame(width: 36, height: 36)
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel("下载本集")
                }
                Button("定位当前") {
                    // ScrollViewReader 会在本轮布局后自动定位。
                }
                .font(Typography.caption)
                .foregroundStyle(Palette.amber)
                .buttonStyle(.plain)
            }
            if model.seasons.count >= 2 {
                SeasonStrip(seasons: model.seasons, currentID: model.drama.id) { entry in
                    model.openSeason(entry, episode: 1)
                }
            }
            Picker("排序", selection: $descending) {
                Text("正序").tag(false)
                Text("倒序").tag(true)
            }
            .pickerStyle(.segmented)
            .tint(Palette.amber)

            ScrollViewReader { proxy in
                ScrollView {
                    LazyVGrid(columns: Array(repeating: GridItem(.flexible(), spacing: 8), count: 5), spacing: 8) {
                        ForEach(sorted) { episode in
                            Button {
                                model.selectEpisode(episode.number)
                            } label: {
                                Text("\(episode.number)")
                                    .font(.system(.subheadline, weight: .semibold))
                                    .foregroundStyle(episode.number == model.episodeNumber ? Palette.amber : Palette.textPrimary)
                                    .frame(maxWidth: .infinity)
                                    .frame(height: 42)
                                    .background(
                                        RoundedRectangle(cornerRadius: 10, style: .continuous)
                                            .fill(episode.number == model.episodeNumber ? Palette.amber.opacity(0.22) : Color.white.opacity(0.06))
                                    )
                                    .overlay(
                                        RoundedRectangle(cornerRadius: 10, style: .continuous)
                                            .strokeBorder(episode.number == model.episodeNumber ? Palette.amber.opacity(0.7) : Color.clear, lineWidth: 1)
                                    )
                            }
                            .buttonStyle(.plain)
                            .id(episode.number)
                        }
                    }
                    .padding(.bottom, 20)
                }
                .scrollIndicators(.hidden)
                .onAppear {
                    proxy.scrollTo(model.episodeNumber, anchor: .center)
                }
            }
        }
        .padding(Metrics.pagePadding)
        .background(AppBackground())
        .task(id: model.drama.id) { await model.loadSeasonsIfNeeded() }
    }
}
