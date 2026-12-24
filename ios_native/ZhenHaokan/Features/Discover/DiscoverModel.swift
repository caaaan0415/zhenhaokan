import Foundation

@MainActor
@Observable
final class DiscoverModel {
    enum Genre: String, CaseIterable {
        case recommend
        case comic
        case ai

        var title: String {
            switch self {
            case .recommend: return "推荐"
            case .comic: return "漫剧"
            case .ai: return "AI剧"
            }
        }

        var category: String {
            switch self {
            case .recommend: return "recommend"
            case .comic: return "comic_series"
            case .ai: return "ai_series"
            }
        }
    }

    var genre: Genre = .recommend
    var items: [Drama] = []
    var loading = false
    var loadingMore = false
    var hasMore = true
    var error: String?
    var index = 0
    var liked: Set<String> = []
    var favorited: Set<String> = []

    private var generation = 0

    nonisolated init() {}

    func load(app: AppModel, force: Bool = false) async {
        guard !loading else { return }
        generation += 1
        let current = generation
        loading = true
        error = nil
        do {
            let page = try await app.api.recommendations(genre: genre.category, force: true)
            guard current == generation else { return }
            items = page.items
            hasMore = page.hasMore
            index = 0
            if app.account.loggedIn {
                if let saved = try? await app.api.hongguoLibrary(kind: "likes") {
                    guard current == generation else { return }
                    liked = Set(saved.items.map(\.id))
                }
                await app.ensureCloudFavorites()
                guard current == generation else { return }
                favorited = app.cloudFavoriteIDs
            } else {
                liked = []
                favorited = []
            }
        } catch {
            guard current == generation else { return }
            self.error = error.localizedDescription
        }
        loading = false
    }

    func loadMore(app: AppModel) async {
        guard !loading, !loadingMore, hasMore, !items.isEmpty else { return }
        loadingMore = true
        do {
            let page = try await app.api.recommendations(genre: genre.category, more: true)
            let existing = Set(items.map(\.id))
            items.append(contentsOf: page.items.filter { !existing.contains($0.id) })
            hasMore = page.hasMore
        } catch {
            hasMore = false
        }
        loadingMore = false
    }

    func select(genre newGenre: Genre, app: AppModel) async {
        guard genre != newGenre else { return }
        genre = newGenre
        items = []
        index = 0
        hasMore = true
        await load(app: app)
    }

    func progress(for drama: Drama, app: AppModel) -> Double? {
        guard let entry = app.library.entry(for: drama.id) else { return nil }
        return entry.progress
    }

    func toggle(_ kind: String, drama: Drama, app: AppModel) async {
        guard app.requireLogin() else { return }
        let wasOn = kind == "likes" ? liked.contains(drama.id) : favorited.contains(drama.id)
        do {
            try await app.api.hongguoCommand(kind: kind, command: wasOn ? "remove" : "add", drama: drama)
            if kind == "likes" {
                if wasOn { liked.remove(drama.id) } else { liked.insert(drama.id) }
            } else {
                if wasOn {
                    favorited.remove(drama.id)
                    app.cloudFavoriteIDs.remove(drama.id)
                } else {
                    favorited.insert(drama.id)
                    app.cloudFavoriteIDs.insert(drama.id)
                }
            }
            let message: String
            if kind == "likes" {
                message = wasOn ? "已取消点赞" : "已点赞"
            } else {
                message = wasOn ? "已取消" : "已收藏"
            }
            app.toast.show(message, style: .success)
        } catch {
            app.toast.show(error.localizedDescription, style: .error)
        }
    }
}
