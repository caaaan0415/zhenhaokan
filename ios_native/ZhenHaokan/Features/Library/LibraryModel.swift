import Foundation

@MainActor
@Observable
final class LibraryModel {
    enum Segment: Int, CaseIterable {
        case history
        case favorites
        case chasing
        case likes
        case reservations

        var title: String {
            switch self {
            case .history: return "历史"
            case .favorites: return "收藏"
            case .chasing: return "追更"
            case .likes: return "点赞"
            case .reservations: return "预约"
            }
        }

        var kind: String {
            switch self {
            case .history: return "history"
            case .favorites: return "favorites"
            case .chasing: return "chasing"
            case .likes: return "likes"
            case .reservations: return "reservations"
            }
        }

        var needsLogin: Bool { self != .history && self != .chasing }
    }

    var segment: Segment = .history
    var loading = false
    var loadingMore = false
    var error: String?
    var cloudItems: [Segment: [Drama]] = [:]
    var cloudPages: [Segment: Int] = [:]
    var hasMore: [Segment: Bool] = [:]
    var syncing = false

    private var generation = 0
    private var lastSyncedAt: Date?
    private var chaseRefreshing = false

    nonisolated init() {}

    func load(app: AppModel, force: Bool = false) async {
        generation += 1
        let current = generation
        if segment == .history {
            if force { app.library.load() }
            await syncHistory(app: app, force: force)
            guard current == generation else { return }
            app.touchLibrary()
            return
        }
        if segment == .chasing {
            if force { app.library.load() }
            await app.syncChaseShelf()
            await refreshChaseCounts(app: app)
            guard current == generation else { return }
            app.touchLibrary()
            return
        }
        guard segment.needsLogin else { return }
        guard app.account.loggedIn else {
            cloudItems[segment] = []
            return
        }
        loading = true
        error = nil
        do {
            let page = try await app.api.hongguoLibrary(kind: segment.kind, page: 1)
            guard current == generation else { return }
            cloudItems[segment] = page.items
            cloudPages[segment] = page.page
            hasMore[segment] = page.hasMore
        } catch {
            guard current == generation else { return }
            self.error = error.localizedDescription
        }
        loading = false
    }

    func loadMore(app: AppModel) async {
        guard segment != .history, !loading, !loadingMore, hasMore[segment] == true else { return }
        guard app.account.loggedIn else { return }
        loadingMore = true
        let next = (cloudPages[segment] ?? 1) + 1
        do {
            let page = try await app.api.hongguoLibrary(kind: segment.kind, page: next)
            let existing = Set((cloudItems[segment] ?? []).map(\.id))
            cloudItems[segment] = (cloudItems[segment] ?? []) + page.items.filter { !existing.contains($0.id) }
            cloudPages[segment] = page.page
            hasMore[segment] = page.hasMore
        } catch {
            hasMore[segment] = false
        }
        loadingMore = false
    }

    func select(_ newSegment: Segment, app: AppModel) async {
        segment = newSegment
        error = nil
        await load(app: app)
    }

    func syncHistory(app: AppModel, force: Bool = false) async {
        guard app.account.loggedIn else { return }
        if !force, let lastSyncedAt, Date().timeIntervalSince(lastSyncedAt) < 120 { return }
        syncing = true
        defer { syncing = false }
        do {
            let watches = try await app.api.historySync()
            lastSyncedAt = Date()
            guard !watches.isEmpty else { return }
            let uploads = app.library.mergeCloud(watches)
            Task {
                do {
                    for entry in uploads.prefix(30) where entry.drama.source == "hongguo" {
                        await app.api.reportProgress(
                            entry.drama,
                            episode: entry.episode,
                            position: entry.position,
                            duration: entry.duration,
                            updatedAt: entry.updatedAt
                        )
                    }
                } catch {
                    // 云端回传失败时保留本机记录。
                }
            }
        } catch {
            // 云端历史失败时保留本机记录。
        }
    }

    func refreshChaseCounts(app: AppModel) async {
        guard !chaseRefreshing else { return }
        chaseRefreshing = true
        defer { chaseRefreshing = false }
        for entry in app.library.chasing.prefix(50) {
            guard let detail = try? await app.api.detail(entry.drama) else { continue }
            app.library.refreshChase(drama: detail.drama, episodes: detail.episodes.count)
        }
    }

    func remove(_ drama: Drama, from segment: Segment, app: AppModel) async {
        if segment == .history {
            app.library.remove(dramaID: drama.id)
            app.touchLibrary()
            return
        }
        if segment == .favorites, app.library.isFavorited(dramaID: drama.id) {
            app.library.removeFavorite(dramaID: drama.id)
            app.touchLibrary()
            app.toast.show("已取消收藏", style: .success)
            return
        }
        if segment == .chasing, app.library.isChasing(dramaID: drama.id) {
            let wasSynced = app.library.chasing.first { $0.drama.id == drama.id }?.synced ?? false
            app.library.removeChase(dramaID: drama.id)
            app.touchLibrary()
            app.toast.show("已取消追更", style: .success)
            if wasSynced, drama.source == "hongguo", app.account.loggedIn {
                try? await app.api.hongguoCommand(kind: "favorites", command: "remove", drama: drama)
            }
            await app.syncChaseShelf()
            return
        }
        let command = "remove"
        do {
            try await app.api.hongguoCommand(kind: segment.kind, command: command, drama: drama)
            var next = cloudItems[segment] ?? []
            next.removeAll { $0.id == drama.id }
            cloudItems[segment] = next
            if segment == .favorites {
                app.cloudFavoriteIDs.remove(drama.id)
                await app.syncChaseShelf()
            }
            app.toast.show("已取消\(segment.title)", style: .success)
        } catch {
            app.toast.show(error.localizedDescription, style: .error)
        }
    }

    func items(app: AppModel) -> [Drama] {
        if segment == .history {
            return app.visibleHistory.map(\.drama)
        }
        if segment == .chasing {
            return app.visibleChasing
        }
        let cloud = cloudItems[segment] ?? []
        guard segment == .favorites else { return cloud }
        let cloudIDs = Set(cloud.map(\.id))
        return cloud + app.visibleLocalFavorites.filter { !cloudIDs.contains($0.id) }
    }

    func entry(for drama: Drama, app: AppModel) -> WatchEntry? {
        app.library.entry(for: drama.id)
    }

    func chaseNewEpisodes(for drama: Drama, app: AppModel) -> Int {
        _ = app.libraryRevision
        return app.library.chasing.first { $0.drama.id == drama.id }?.newEpisodes ?? 0
    }
}
