import SwiftUI

struct DramaDetailView: View {
    let drama: Drama
    @Environment(AppModel.self) private var app
    @Environment(\.dismiss) private var dismiss
    @State private var detail: DramaDetail?
    @State private var loading = true
    @State private var error: String?
    @State private var selecting = false
    @State private var selected: Set<Int> = []
    @State private var enqueueing = false

    private var leadingPlacement: ToolbarItemPlacement {
        #if os(iOS)
        .topBarLeading
        #else
        .navigation
        #endif
    }

    private var trailingPlacement: ToolbarItemPlacement {
        #if os(iOS)
        .topBarTrailing
        #else
        .primaryAction
        #endif
    }

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 16) {
                    header
                    if loading {
                        LoadingBlock()
                    } else if let error {
                        ErrorStateView(message: error) { Task { await load() } }
                    } else if let detail {
                        if !SourceSwitcher.selections(for: drama, app: app).isEmpty {
                            sourceRow
                        }
                        episodeGrid(detail)
                    }
                }
                .padding(Metrics.pagePadding)
                .padding(.bottom, 40)
            }
            .background(AppBackground())
            .toolbar {
                ToolbarItem(placement: leadingPlacement) {
                    Button("关闭") { dismiss() }
                }
                ToolbarItem(placement: trailingPlacement) {
                    Button("下载") { selecting.toggle() }
                        .disabled(detail == nil)
                }
            }
            .safeAreaInset(edge: .bottom) {
                if selecting, let detail {
                    downloadBar(detail)
                }
            }
        }
        .tint(Palette.amber)
        .task { await load() }
    }

    private var header: some View {
        HStack(alignment: .top, spacing: 14) {
            CoverImage(drama: detail?.drama ?? drama, maxPixel: 700)
                .frame(width: 112, height: 156)
                .clipShape(RoundedRectangle(cornerRadius: Metrics.posterRadius, style: .continuous))
            VStack(alignment: .leading, spacing: 8) {
                Text(detail?.drama.title ?? drama.title)
                    .font(.system(.title2, weight: .bold))
                    .foregroundStyle(Palette.textPrimary)
                    .lineLimit(2)
                HStack(spacing: 6) {
                    TagChip(text: SourceName.short(drama.source), tint: Palette.amber)
                    TagChip(text: (detail?.drama ?? drama).episodeLabel)
                    if let status = detail?.drama.releaseStatus, !status.isEmpty, status != "unknown" {
                        TagChip(text: detail?.drama.releaseLabel ?? "")
                    }
                }
                Text((detail?.drama ?? drama).detail)
                    .font(Typography.caption)
                    .foregroundStyle(Palette.textSecondary)
                    .lineLimit(4)
                HStack(spacing: 10) {
                    GlassCapsuleButton(
                        title: app.library.entry(for: drama.id).map { "继续观看 · 第\($0.episode)集" } ?? "开始观看",
                        systemImage: "play.fill",
                        prominent: true
                    ) {
                        dismiss()
                        app.play(drama)
                    }
                    if drama.canChase {
                        GlassCapsuleButton(
                            title: chasing ? "已追更" : "追更",
                            systemImage: chasing ? "bell.badge.fill" : "bell.badge"
                        ) {
                            let added = app.library.toggleChase(drama, episodes: detail?.episodes.count ?? drama.episodes)
                            app.touchLibrary()
                            app.toast.show(added ? "已追更，新集数会出现在 我的 › 追更" : "已取消追更", style: .success)
                            Task {
                                if drama.source == "hongguo", app.account.loggedIn {
                                    try? await app.api.hongguoCommand(
                                        kind: "favorites",
                                        command: added ? "add" : "remove",
                                        drama: drama
                                    )
                                }
                                await app.syncChaseShelf()
                            }
                        }
                    }
                }
            }
            Spacer(minLength: 0)
        }
    }

    private var chasing: Bool {
        _ = app.libraryRevision
        return app.library.isChasing(dramaID: drama.id)
    }

    private var sourceRow: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text("片源")
                .font(Typography.caption)
                .foregroundStyle(Palette.textSecondary)
            HStack(spacing: 8) {
                ForEach(SourceSwitcher.selections(for: drama, app: app)) { selection in
                    Button {
                        Task {
                            await app.switchSource(
                                for: drama,
                                to: selection.group,
                                episode: app.library.entry(for: drama.id)?.episode,
                                position: app.library.entry(for: drama.id)?.position
                            )
                            dismiss()
                        }
                    } label: {
                        Text(selection.title)
                            .font(Typography.badge)
                            .foregroundStyle(selection.isCurrent ? Palette.amber : Palette.textSecondary)
                            .padding(.horizontal, 10)
                            .padding(.vertical, 6)
                            .background(
                                Capsule().fill(selection.isCurrent ? Palette.amber.opacity(0.16) : Color.white.opacity(0.06))
                            )
                    }
                    .buttonStyle(.plain)
                    .disabled(!selection.enabled)
                }
            }
        }
    }

    private func episodeGrid(_ detail: DramaDetail) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            SectionHeader(title: "选集", actionTitle: selecting ? "取消选择" : "选择下载") {
                selecting.toggle()
                selected = []
            }
            LazyVGrid(columns: Array(repeating: GridItem(.flexible(), spacing: 8), count: 5), spacing: 8) {
                ForEach(detail.episodes) { episode in
                    let chosen = selected.contains(episode.number)
                    Button {
                        if selecting {
                            if chosen { selected.remove(episode.number) } else { selected.insert(episode.number) }
                        } else {
                            dismiss()
                            app.play(drama, episode: episode.number)
                        }
                    } label: {
                        Text("\(episode.number)")
                            .font(.system(.subheadline, weight: .semibold))
                            .foregroundStyle(chosen || app.library.entry(for: drama.id)?.episode == episode.number ? Palette.amber : Palette.textPrimary)
                            .frame(maxWidth: .infinity)
                            .frame(height: 40)
                            .background(
                                RoundedRectangle(cornerRadius: 9, style: .continuous)
                                    .fill(chosen ? Palette.amber.opacity(0.22) : Color.white.opacity(0.06))
                            )
                            .overlay(
                                RoundedRectangle(cornerRadius: 9, style: .continuous)
                                    .strokeBorder(chosen ? Palette.amber.opacity(0.6) : Color.clear, lineWidth: 1)
                            )
                    }
                    .buttonStyle(.plain)
                }
            }
        }
    }

    private func downloadBar(_ detail: DramaDetail) -> some View {
        HStack(spacing: 12) {
            Text(selected.isEmpty ? "选择要下载的集" : "已选 \(selected.count) 集")
                .font(Typography.caption)
                .foregroundStyle(Palette.textSecondary)
            Spacer()
            GlassCapsuleButton(title: "全选", prominent: false) {
                selected = Set(detail.episodes.map(\.number))
            }
            GlassCapsuleButton(title: enqueueing ? "加入中" : "加入下载", systemImage: "arrow.down.circle", prominent: true) {
                guard !selected.isEmpty, !enqueueing else { return }
                enqueueing = true
                Task {
                    do {
                        let episodes = detail.episodes.filter { selected.contains($0.number) }
                        let added = try await app.api.enqueueDownloads(detail, episodes: episodes)
                        app.toast.show("已加入 \(added) 集下载", style: .success)
                        selecting = false
                        selected = []
                    } catch {
                        app.toast.show(error.localizedDescription, style: .error)
                    }
                    enqueueing = false
                }
            }
        }
        .padding(.horizontal, Metrics.pagePadding)
        .padding(.vertical, 10)
        .background(.regularMaterial)
    }

    private func load() async {
        loading = true
        error = nil
        do {
            detail = try await app.api.detail(drama)
        } catch {
            self.error = error.localizedDescription
        }
        loading = false
    }
}
