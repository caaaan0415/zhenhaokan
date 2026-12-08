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
            if genre == .recommend {
                let pool = try await randomPool(app: app, more: false)
                guard current == generation else { return }
                items = pool
                hasMore = true
                index = 0
            } else {
                let page = try await app.api.recommendations(genre: genre.category, force: true)
                guard current == generation else { return }
                items = page.items
                hasMore = page.hasMore
                index = 0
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
        if genre == .recommend {
            let pool = (try? await randomPool(app: app, more: true)) ?? []
            let existing = Set(items.map(\.id))
            let added = pool.filter { !existing.contains($0.id) }
            items.append(contentsOf: added)
            hasMore = !added.isEmpty
            if items.count > 120 {
                items = Array(items.prefix(120))
            }
        } else {
            do {
                let page = try await app.api.recommendations(genre: genre.category, more: true)
                let existing = Set(items.map(\.id))
                items.append(contentsOf: page.items.filter { !existing.contains($0.id) })
                hasMore = page.hasMore
            } catch {
                hasMore = false
            }
        }
        loadingMore = false
    }

    private func randomPool(app: AppModel, more: Bool) async throws -> [Drama] {
        async let comicPage = fetch(app: app, genre: .comic, more: more)
        async let aiPage = fetch(app: app, genre: .ai, more: more)
        let (comic, ai) = await (comicPage, aiPage)
        guard !(comic == nil && ai == nil) else {
            throw CoreFailure("推荐暂时没有内容，请稍后重试")
        }
        var pool: [Drama] = []
        pool.append(contentsOf: comic?.items ?? [])
        pool.append(contentsOf: ai?.items ?? [])
        pool.shuffle()
        var seen = Set<String>()
        var result: [Drama] = []
        for drama in pool where !drama.id.isEmpty {
            if seen.contains(drama.id) { continue }
            if isRealPersonDrama(drama) { continue }
            seen.insert(drama.id)
            result.append(drama)
        }
        return result
    }

    private func fetch(app: AppModel, genre: Genre, more: Bool) async -> CatalogPage? {
        try? await app.api.recommendations(genre: genre.category, more: more, force: !more)
    }

    private func isRealPersonDrama(_ drama: Drama) -> Bool {
        let text = drama.category + " " + drama.tags.joined(separator: " ")
        return text.contains("真人")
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
                if wasOn { favorited.remove(drama.id) } else { favorited.insert(drama.id) }
            }
            app.toast.show(wasOn ? "已取消" : "已收藏", style: .success)
        } catch {
            app.toast.show(error.localizedDescription, style: .error)
        }
    }
}
