import Observation
import SwiftUI

@MainActor
@Observable
final class ChaseCenter {
    private struct StateFile: Codable {
        var version = 1
        var lastCheckAt: Date?
    }

    struct Update: Identifiable {
        var drama: Drama
        var newEpisodes: Int

        var id: String { drama.id }
    }

    private(set) var pendingUpdates: [Update] = []

    private var state = StateFile()
    private var checking = false

    private let encoder: JSONEncoder
    private let decoder: JSONDecoder

    var pendingUpdate: Update? { pendingUpdates.first }

    init() {
        encoder = JSONEncoder()
        encoder.dateEncodingStrategy = .millisecondsSince1970
        decoder = JSONDecoder()
        decoder.dateDecodingStrategy = .millisecondsSince1970
        load()
    }

    private var stateURL: URL {
        AppPaths.root.appendingPathComponent("chase-state.json")
    }

    func load() {
        guard let data = try? Data(contentsOf: stateURL),
              let decoded = try? decoder.decode(StateFile.self, from: data) else { return }
        state = decoded
    }

    private func save() {
        guard let data = try? encoder.encode(state) else { return }
        try? data.write(to: stateURL, options: .atomic)
    }

    func dismissUpdate() {
        guard !pendingUpdates.isEmpty else { return }
        pendingUpdates.removeFirst()
    }

    func check(app: AppModel, force: Bool = false) async {
        guard case AppModel.Phase.ready = app.phase, !checking else { return }
        guard !app.library.chasing.isEmpty else { return }
        if !force, let last = state.lastCheckAt, Date().timeIntervalSince(last) < 600 { return }
        checking = true
        defer { checking = false }
        await app.syncChaseShelf()
        var updates: [Update] = []
        for entry in app.library.chasing.prefix(50) {
            if entry.drama.source != "hongguo", !app.channelsUnlocked { continue }
            guard let detail = try? await app.api.detail(entry.drama) else { continue }
            let current = detail.episodes.count
            guard current > 0 else { continue }
            if current > entry.notifiedEpisodes {
                updates.append(Update(drama: detail.drama, newEpisodes: current - entry.notifiedEpisodes))
                app.library.markChaseNotified(dramaID: entry.drama.id, episodes: current)
            }
            app.library.refreshChase(drama: detail.drama, episodes: current)
        }
        state.lastCheckAt = Date()
        if !updates.isEmpty {
            pendingUpdates = updates
        }
        save()
    }
}

struct ChaseBanner: View {
    let update: ChaseCenter.Update
    let play: () -> Void
    let dismiss: () -> Void

    var body: some View {
        HStack(spacing: 10) {
            Button(action: play) {
                HStack(spacing: 10) {
                    Image(systemName: "bell.badge.fill")
                        .font(.system(size: 15, weight: .bold))
                        .foregroundStyle(Palette.amber)
                    VStack(alignment: .leading, spacing: 2) {
                        Text("《\(update.drama.title)》更新了 \(update.newEpisodes) 集")
                            .font(.system(.footnote, weight: .semibold))
                            .foregroundStyle(Palette.textPrimary)
                            .lineLimit(1)
                        Text("追的剧有新集数，点击接着看")
                            .font(Typography.caption)
                            .foregroundStyle(Palette.textSecondary)
                    }
                }
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            Button(action: dismiss) {
                Image(systemName: "xmark")
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundStyle(Palette.textSecondary)
                    .frame(width: 26, height: 26)
                    .contentShape(Circle())
            }
            .buttonStyle(.plain)
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 10)
        .background {
            Capsule().fill(.regularMaterial)
                .overlay(Capsule().strokeBorder(Palette.amber.opacity(0.35), lineWidth: 0.8))
        }
        .padding(.horizontal, 24)
        .padding(.top, 8)
        .transition(.move(edge: .top).combined(with: .opacity))
    }
}