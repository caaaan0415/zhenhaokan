import Observation
import SwiftUI

@MainActor
@Observable
final class ReservationCenter {
    private struct StateFile: Codable {
        var version = 1
        var notified: [String] = []
        var reservedUpcoming: [String] = []
        var lastCheckAt: Date?
    }

    private(set) var pendingAlerts: [Drama] = []
    private(set) var upcomingReserved: Set<String> = []

    private var state = StateFile()
    private var seeded = false
    private var checking = false

    private let encoder: JSONEncoder
    private let decoder: JSONDecoder

    var pendingAlert: Drama? { pendingAlerts.first }

    init() {
        encoder = JSONEncoder()
        encoder.dateEncodingStrategy = .millisecondsSince1970
        decoder = JSONDecoder()
        decoder.dateDecodingStrategy = .millisecondsSince1970
        load()
    }

    private var stateURL: URL {
        AppPaths.root.appendingPathComponent("reservation-state.json")
    }

    func load() {
        guard let data = try? Data(contentsOf: stateURL),
              let decoded = try? decoder.decode(StateFile.self, from: data) else { return }
        state = decoded
        seeded = true
        upcomingReserved = Set(decoded.reservedUpcoming)
    }

    private func save() {
        state.reservedUpcoming = Array(upcomingReserved)
        guard let data = try? encoder.encode(state) else { return }
        try? data.write(to: stateURL, options: .atomic)
    }

    func isReserved(_ seriesID: String) -> Bool {
        upcomingReserved.contains(seriesID)
    }

    func markReserved(_ seriesID: String) {
        upcomingReserved.insert(seriesID)
        save()
    }

    func markUnreserved(_ seriesID: String) {
        upcomingReserved.remove(seriesID)
        save()
    }

    func dismissAlert() {
        guard !pendingAlerts.isEmpty else { return }
        pendingAlerts.removeFirst()
    }

    func check(app: AppModel, force: Bool = false) async {
        guard case AppModel.Phase.ready = app.phase, app.account.loggedIn, !checking else { return }
        if !force, let last = state.lastCheckAt, Date().timeIntervalSince(last) < 600 { return }
        checking = true
        defer { checking = false }
        var items: [Drama] = []
        do {
            var page = 1
            while page <= 10 {
                let result = try await app.api.hongguoLibrary(kind: "reservations", page: page)
                items.append(contentsOf: result.items)
                guard result.hasMore else { break }
                page += 1
            }
        } catch {
            return
        }
        state.lastCheckAt = Date()
        var onlineDramas: [Drama] = []
        var onlineIDs = Set<String>()
        var upcoming = Set<String>()
        for drama in items {
            guard !drama.sourceId.isEmpty else { continue }
            if drama.releaseStatus == "upcoming" || drama.category.hasPrefix("待上线") {
                upcoming.insert(drama.sourceId)
            } else {
                onlineIDs.insert(drama.sourceId)
                onlineDramas.append(drama)
            }
        }
        upcomingReserved = upcoming
        if !seeded {
            seeded = true
            state.notified = Array(onlineIDs)
            save()
            return
        }
        let fresh = onlineDramas.filter { !state.notified.contains($0.sourceId) }
        if !fresh.isEmpty {
            pendingAlerts = fresh
            state.notified.append(contentsOf: fresh.map(\.sourceId))
        }
        save()
    }
}

struct ReservationBanner: View {
    let drama: Drama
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
                        Text("《\(drama.title)》已上线")
                            .font(.system(.footnote, weight: .semibold))
                            .foregroundStyle(Palette.textPrimary)
                            .lineLimit(1)
                        Text("预约的剧可以看了，点击观看")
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