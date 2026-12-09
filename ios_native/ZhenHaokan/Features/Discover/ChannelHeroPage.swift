import SwiftUI

struct ChannelHeroPage: View {
    let drama: Drama
    let active: Bool
    let onOpenDetail: () -> Void
    @Environment(AppModel.self) private var app

    private var entry: WatchEntry? {
        app.library.entry(for: drama.id)
    }

    private var ctaTitle: String {
        guard let entry, entry.episode > 0 else { return "开始观看" }
        return "继续观看 · 第\(entry.episode)集"
    }

    var body: some View {
        ZStack(alignment: .bottomLeading) {
            CoverImage(drama: drama, maxPixel: 1400)
                .overlay { HeroPreview(drama: drama, active: active && app.player == nil) }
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
            content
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

    private var content: some View {
        VStack(alignment: .leading, spacing: 10) {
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
                if !drama.releaseStatus.isEmpty, drama.releaseStatus != "unknown" {
                    Text(drama.releaseLabel)
                        .font(Typography.badge)
                        .foregroundStyle(Palette.textSecondary)
                }
            }
            Text(drama.title)
                .font(.system(size: 34, weight: .black))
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
        .padding(.trailing, 24)
        .padding(.bottom, 108)
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}
