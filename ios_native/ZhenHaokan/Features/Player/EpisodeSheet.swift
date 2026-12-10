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
    }
}

struct EpisodeSheet: View {
    let episodes: [Episode]
    let current: Int
    var seasons: [SeasonEntry] = []
    var currentSeasonID: String = ""
    var onSeason: (SeasonEntry) -> Void = { _ in }
    let onSelect: (Int) -> Void
    @Environment(\.dismiss) private var dismiss
    @State private var descending = false

    private var sorted: [Episode] {
        descending ? episodes.reversed() : episodes
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            HStack {
                VStack(alignment: .leading, spacing: 3) {
                    Text("选集 · 共 \(episodes.count) 集")
                        .font(.system(.headline, weight: .bold))
                        .foregroundStyle(Palette.textPrimary)
                    Text("第\(current)集")
                        .font(Typography.caption)
                        .foregroundStyle(Palette.textSecondary)
                }
                Spacer()
                Button("定位当前") {
                    // ScrollViewReader 会在本轮布局后自动定位。
                }
                .font(Typography.caption)
                .foregroundStyle(Palette.amber)
                .buttonStyle(.plain)
            }
            Picker("排序", selection: $descending) {
                Text("正序").tag(false)
                Text("倒序").tag(true)
            }
            .pickerStyle(.segmented)
            .tint(Palette.amber)
            if seasons.count >= 2 {
                SeasonStrip(seasons: seasons, currentID: currentSeasonID, onSelect: onSeason)
            }

            ScrollViewReader { proxy in
                ScrollView {
                    LazyVGrid(columns: Array(repeating: GridItem(.flexible(), spacing: 8), count: 5), spacing: 8) {
                        ForEach(sorted) { episode in
                            Button {
                                onSelect(episode.number)
                            } label: {
                                Text("\(episode.number)")
                                    .font(.system(.subheadline, weight: .semibold))
                                    .foregroundStyle(episode.number == current ? Palette.amber : Palette.textPrimary)
                                    .frame(maxWidth: .infinity)
                                    .frame(height: 42)
                                    .background(
                                        RoundedRectangle(cornerRadius: 10, style: .continuous)
                                            .fill(episode.number == current ? Palette.amber.opacity(0.22) : Color.white.opacity(0.06))
                                    )
                                    .overlay(
                                        RoundedRectangle(cornerRadius: 10, style: .continuous)
                                            .strokeBorder(episode.number == current ? Palette.amber.opacity(0.7) : Color.clear, lineWidth: 1)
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
                    proxy.scrollTo(current, anchor: .center)
                }
            }
        }
        .padding(Metrics.pagePadding)
        .background(AppBackground())
    }
}
