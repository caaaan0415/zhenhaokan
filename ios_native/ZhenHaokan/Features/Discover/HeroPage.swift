import SwiftUI

struct HeroPage: View {
    let drama: Drama
    let index: Int
    let current: Bool
    var minimal = false
    @Environment(AppModel.self) private var app
    @Environment(DiscoverModel.self) private var model
    let onOpenDetail: () -> Void

    private var entry: WatchEntry? {
        app.library.entry(for: drama.id)
    }

    private var ctaTitle: String {
        guard let entry else { return "开始观看" }
        return entry.episode > 0 ? "继续观看 · 第\(entry.episode)集" : "继续观看"
    }

    var body: some View {
        ZStack(alignment: .bottomLeading) {
            CoverImage(drama: drama, maxPixel: 1400)
                .overlay { HeroPreview(drama: drama, active: current && app.player == nil) }
            LinearGradient(
                stops: [
                    .init(color: .black.opacity(0.55), location: 0),
                    .init(color: .clear, location: 0.26),
                    .init(color: .clear, location: 0.42),
                    .init(color: .black.opacity(0.72), location: 0.72),
                    .init(color: .black.opacity(0.96), location: 1),
                ],
                startPoint: .top,
                endPoint: .bottom
            )
            if minimal {
                minimalContent
            } else {
                content
                actionRail
            }
        }
        .clipped()
        .contentShape(Rectangle())
        .contextMenu {
            SourceMenuContent(drama: drama)
        } preview: {
            PosterPreviewCard(drama: drama)
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel("\(drama.title)，\(SourceName.short(drama.source))，\(drama.episodeLabel)")
    }

    private var minimalContent: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 7) {
                Text(SourceName.short(drama.source))
                    .font(Typography.badge)
                    .foregroundStyle(Palette.amber)
                    .padding(.horizontal, 7)
                    .padding(.vertical, 3)
                    .background(Palette.amber.opacity(0.18), in: Capsule())
                Text(drama.episodeLabel)
                    .font(Typography.badge)
                    .foregroundStyle(Palette.textSecondary)
            }
            Text(drama.title)
                .font(.system(size: 30, weight: .black))
                .foregroundStyle(Palette.textPrimary)
                .lineLimit(2)
                .minimumScaleFactor(0.7)
        }
        .padding(.leading, Metrics.pagePadding)
        .padding(.trailing, Metrics.pagePadding)
        .padding(.bottom, 40)
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private var content: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack(spacing: 7) {
                Text(SourceName.short(drama.source))
                    .font(Typography.badge)
                    .foregroundStyle(Palette.amber)
                    .padding(.horizontal, 7)
                    .padding(.vertical, 3)
                    .background(Palette.amber.opacity(0.18), in: Capsule())
                Text("第 \(entry?.episode ?? 1) 集 · \(drama.episodeLabel)")
                    .font(Typography.badge)
                    .foregroundStyle(Palette.textSecondary)
                if !drama.releaseStatus.isEmpty, drama.releaseStatus != "unknown" {
                    Text(drama.releaseLabel)
                        .font(Typography.badge)
                        .foregroundStyle(Palette.textSecondary)
                }
            }
            Text(drama.title)
                .font(.system(size: 36, weight: .black))
                .foregroundStyle(Palette.textPrimary)
                .lineLimit(2)
                .minimumScaleFactor(0.7)
            if !drama.tags.isEmpty {
                HStack(spacing: 6) {
                    ForEach(drama.tags.prefix(3), id: \.self) { tag in
                        TagChip(text: tag, tint: Palette.textSecondary)
                    }
                }
            }
            if !drama.detail.isEmpty {
                Text(drama.detail)
                    .font(Typography.body)
                    .foregroundStyle(Palette.textSecondary)
                    .lineLimit(2)
            }
            HStack(spacing: 10) {
                GlassCapsuleButton(title: ctaTitle, systemImage: "play.fill", prominent: true) {
                    app.play(drama)
                }
                GlassCapsuleButton(title: "详情") {
                    onOpenDetail()
                }
            }
            .padding(.top, 4)
        }
        .padding(.leading, Metrics.pagePadding)
        .padding(.trailing, 76)
        .padding(.bottom, 108)
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private var actionRail: some View {
        VStack(spacing: 14) {
            GlassCircleButton(
                systemImage: model.liked.contains(drama.id) ? "hand.thumbsup.fill" : "hand.thumbsup",
                label: "点赞",
                selected: model.liked.contains(drama.id)
            ) {
                Task { await model.toggle("likes", drama: drama, app: app) }
            }
            GlassCircleButton(
                systemImage: model.favorited.contains(drama.id) ? "bookmark.fill" : "bookmark",
                label: "收藏",
                selected: model.favorited.contains(drama.id)
            ) {
                Task { await model.toggle("favorites", drama: drama, app: app) }
            }
            ShareLink(item: "\(drama.title) · \(SourceName.short(drama.source)) · \(drama.episodeLabel)") {
                VStack(spacing: 4) {
                    Image(systemName: "square.and.arrow.up")
                        .font(.system(size: 19, weight: .semibold))
                        .foregroundStyle(Palette.textPrimary)
                        .frame(width: 44, height: 44)
                        .background(Circle().fill(.ultraThinMaterial))
                        .overlay(Circle().strokeBorder(Color.white.opacity(0.14), lineWidth: 0.6))
                    Text("分享")
                        .font(Typography.badge)
                        .foregroundStyle(Palette.textSecondary)
                }
            }
            Menu {
                Button("查看详情", systemImage: "info.circle") { onOpenDetail() }
                Button("下载与选集", systemImage: "arrow.down.circle") { onOpenDetail() }
            } label: {
                VStack(spacing: 4) {
                    Image(systemName: "ellipsis")
                        .font(.system(size: 19, weight: .bold))
                        .foregroundStyle(Palette.textPrimary)
                        .frame(width: 44, height: 44)
                        .background(Circle().fill(.ultraThinMaterial))
                        .overlay(Circle().strokeBorder(Color.white.opacity(0.14), lineWidth: 0.6))
                    Text("更多")
                        .font(Typography.badge)
                        .foregroundStyle(Palette.textSecondary)
                }
            }
            .menuIndicator(.hidden)
            #if os(macOS)
            .menuStyle(.borderlessButton)
            .buttonStyle(.plain)
            #endif
        }
        .padding(.trailing, 12)
        .padding(.bottom, 110)
        .frame(maxWidth: .infinity, alignment: .trailing)
        .frame(maxHeight: .infinity, alignment: .bottom)
    }
}
