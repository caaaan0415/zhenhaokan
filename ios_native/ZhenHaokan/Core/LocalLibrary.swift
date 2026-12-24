import Foundation

struct WatchEntry: Codable, Identifiable, Hashable, Sendable {
    var drama: Drama
    var episode: Int
    var position: Double
    var duration: Double
    var updatedAt: Date

    var id: String { drama.id }
    var finished: Bool { duration > 1 && position >= duration - 1 }

    var progress: Double {
        guard duration > 1 else { return 0 }
        return min(max(position / duration, 0), 1)
    }

    var remainingLabel: String {
        guard duration > position else { return "" }
        let seconds = Int((duration - position).rounded())
        return String(format: "%d:%02d", seconds / 60, seconds % 60)
    }
}

struct ChaseEntry: Codable, Identifiable, Hashable, Sendable {
    var drama: Drama
    var addedAt: Date
    var lastKnownEpisodes: Int
    var notifiedEpisodes: Int = 0
    var newEpisodes: Int = 0
    var synced: Bool = false

    var id: String { drama.id }

    private enum CodingKeys: String, CodingKey {
        case drama, addedAt, lastKnownEpisodes, notifiedEpisodes, newEpisodes, synced
    }

    init(
        drama: Drama,
        addedAt: Date = .now,
        lastKnownEpisodes: Int,
        notifiedEpisodes: Int = 0,
        newEpisodes: Int = 0,
        synced: Bool = false
    ) {
        self.drama = drama
        self.addedAt = addedAt
        self.lastKnownEpisodes = lastKnownEpisodes
        self.notifiedEpisodes = notifiedEpisodes
        self.newEpisodes = newEpisodes
        self.synced = synced
    }

    init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        drama = try container.decodeIfPresent(Drama.self, forKey: .drama) ?? Drama()
        addedAt = try container.decodeIfPresent(Date.self, forKey: .addedAt) ?? .now
        lastKnownEpisodes = try container.decodeIfPresent(Int.self, forKey: .lastKnownEpisodes) ?? 0
        notifiedEpisodes = try container.decodeIfPresent(Int.self, forKey: .notifiedEpisodes) ?? 0
        newEpisodes = try container.decodeIfPresent(Int.self, forKey: .newEpisodes) ?? 0
        synced = try container.decodeIfPresent(Bool.self, forKey: .synced) ?? false
    }
}

struct AppSettings: Codable, Sendable {
    var source = "hongguo"
    var quality = 0
    var danmaku = true
    var autoNext = true
    var discoverPreview = false
    var glass = true
    var pictureBrightness: Double = 0.65
    var pictureSaturation: Double = 0.5
    var pictureContrast: Double = 0.5
    var pictureSharpness: Double = 0.5
    var pictureHue: Double = 0.5
    var pictureTemperature: Double = 0.5
    var pictureVignette: Double = 0.5
    var volume: Double = 1

    init() {}

    private enum CodingKeys: String, CodingKey {
        case source, quality, danmaku, autoNext, discoverPreview, glass
        case pictureBrightness, pictureSaturation, pictureContrast, pictureSharpness
        case pictureHue, pictureTemperature, pictureVignette, volume
    }

    init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        source = try container.decodeIfPresent(String.self, forKey: .source) ?? source
        quality = try container.decodeIfPresent(Int.self, forKey: .quality) ?? quality
        danmaku = try container.decodeIfPresent(Bool.self, forKey: .danmaku) ?? danmaku
        autoNext = try container.decodeIfPresent(Bool.self, forKey: .autoNext) ?? autoNext
        discoverPreview = try container.decodeIfPresent(Bool.self, forKey: .discoverPreview) ?? discoverPreview
        glass = try container.decodeIfPresent(Bool.self, forKey: .glass) ?? glass
        pictureBrightness = try container.decodeIfPresent(Double.self, forKey: .pictureBrightness) ?? pictureBrightness
        if pictureBrightness == 0.65 { pictureBrightness = 0.5 }
        pictureSaturation = try container.decodeIfPresent(Double.self, forKey: .pictureSaturation) ?? pictureSaturation
        pictureContrast = try container.decodeIfPresent(Double.self, forKey: .pictureContrast) ?? pictureContrast
        pictureSharpness = try container.decodeIfPresent(Double.self, forKey: .pictureSharpness) ?? pictureSharpness
        pictureHue = try container.decodeIfPresent(Double.self, forKey: .pictureHue) ?? pictureHue
        pictureTemperature = try container.decodeIfPresent(Double.self, forKey: .pictureTemperature) ?? pictureTemperature
        pictureVignette = try container.decodeIfPresent(Double.self, forKey: .pictureVignette) ?? pictureVignette
        volume = try container.decodeIfPresent(Double.self, forKey: .volume) ?? volume
    }
}

struct LibraryFile: Codable, Sendable {
    var version = 1
    var settings = AppSettings()
    var history: [WatchEntry] = []
    var favorites: [Drama] = []
    var chasing: [ChaseEntry] = []
    var recentSearches: [String] = []

    private enum CodingKeys: String, CodingKey {
        case version, settings, history, favorites, chasing, recentSearches
    }

    init() {}

    init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        version = try container.decodeIfPresent(Int.self, forKey: .version) ?? version
        settings = try container.decodeIfPresent(AppSettings.self, forKey: .settings) ?? settings
        history = try container.decodeIfPresent([WatchEntry].self, forKey: .history) ?? history
        favorites = try container.decodeIfPresent([Drama].self, forKey: .favorites) ?? favorites
        chasing = try container.decodeIfPresent([ChaseEntry].self, forKey: .chasing) ?? chasing
        recentSearches = try container.decodeIfPresent([String].self, forKey: .recentSearches) ?? recentSearches
    }
}

@MainActor
final class LocalLibrary {
    private(set) var file = LibraryFile()
    private let encoder: JSONEncoder
    private let decoder: JSONDecoder

    init() {
        encoder = JSONEncoder()
        encoder.dateEncodingStrategy = .millisecondsSince1970
        decoder = JSONDecoder()
        decoder.dateDecodingStrategy = .millisecondsSince1970
        load()
    }

    var settings: AppSettings {
        get { file.settings }
        set { file.settings = newValue; save() }
    }

    var history: [WatchEntry] {
        file.history.sorted { $0.updatedAt > $1.updatedAt }
    }

    var favorites: [Drama] {
        file.favorites
    }

    func isFavorited(dramaID: String) -> Bool {
        file.favorites.contains { $0.id == dramaID }
    }

    @discardableResult
    func toggleFavorite(_ drama: Drama) -> Bool {
        guard !drama.id.isEmpty else { return false }
        if let index = file.favorites.firstIndex(where: { $0.id == drama.id }) {
            file.favorites.remove(at: index)
            save()
            return false
        }
        file.favorites.insert(drama, at: 0)
        if file.favorites.count > 200 {
            file.favorites = Array(file.favorites.prefix(200))
        }
        save()
        return true
    }

    func removeFavorite(dramaID: String) {
        guard file.favorites.contains(where: { $0.id == dramaID }) else { return }
        file.favorites.removeAll { $0.id == dramaID }
        save()
    }

    var chasing: [ChaseEntry] {
        file.chasing
    }

    func isChasing(dramaID: String) -> Bool {
        file.chasing.contains { $0.drama.id == dramaID }
    }

    @discardableResult
    func toggleChase(_ drama: Drama, episodes: Int) -> Bool {
        guard !drama.id.isEmpty else { return false }
        if let index = file.chasing.firstIndex(where: { $0.drama.id == drama.id }) {
            file.chasing.remove(at: index)
            save()
            return false
        }
        let known = max(episodes, 0)
        file.chasing.insert(ChaseEntry(
            drama: drama,
            addedAt: .now,
            lastKnownEpisodes: known,
            notifiedEpisodes: known,
            newEpisodes: 0
        ), at: 0)
        if file.chasing.count > 200 {
            file.chasing = Array(file.chasing.prefix(200))
        }
        save()
        return true
    }

    func removeChase(dramaID: String) {
        guard file.chasing.contains(where: { $0.drama.id == dramaID }) else { return }
        file.chasing.removeAll { $0.drama.id == dramaID }
        save()
    }

    func markChaseSeen(dramaID: String) {
        guard let index = file.chasing.firstIndex(where: { $0.drama.id == dramaID }),
              file.chasing[index].newEpisodes > 0 else { return }
        file.chasing[index].newEpisodes = 0
        save()
    }

    func markChaseNotified(dramaID: String, episodes: Int) {
        guard let index = file.chasing.firstIndex(where: { $0.drama.id == dramaID }) else { return }
        file.chasing[index].notifiedEpisodes = episodes
        save()
    }

    @discardableResult
    func mergeChaseShelf(_ dramas: [Drama]) -> Bool {
        var changed = false
        for drama in dramas where !drama.id.isEmpty {
            if let index = file.chasing.firstIndex(where: { $0.drama.id == drama.id }) {
                var entry = file.chasing[index]
                if !entry.synced {
                    entry.synced = true
                    changed = true
                }
                let merged = entry.drama.merged(with: drama)
                if merged != entry.drama {
                    entry.drama = merged
                    changed = true
                }
                file.chasing[index] = entry
            } else {
                file.chasing.insert(ChaseEntry(
                    drama: drama,
                    lastKnownEpisodes: max(drama.episodes, 0),
                    notifiedEpisodes: max(drama.episodes, 0),
                    synced: true
                ), at: 0)
                changed = true
            }
        }
        let shelfIDs = Set(dramas.map(\.id))
        let before = file.chasing.count
        file.chasing.removeAll { $0.synced && !shelfIDs.contains($0.id) }
        if file.chasing.count != before { changed = true }
        if changed { save() }
        return changed
    }

    func refreshChase(drama: Drama, episodes: Int) {
        guard let index = file.chasing.firstIndex(where: { $0.drama.id == drama.id }) else { return }
        var entry = file.chasing[index]
        entry.drama = entry.drama.merged(with: drama)
        if entry.lastKnownEpisodes == 0, entry.notifiedEpisodes == 0, episodes > 0 {
            entry.lastKnownEpisodes = episodes
            entry.notifiedEpisodes = episodes
        } else if episodes > entry.lastKnownEpisodes {
            entry.newEpisodes += episodes - entry.lastKnownEpisodes
            entry.lastKnownEpisodes = episodes
        }
        file.chasing[index] = entry
        save()
    }

    var continueWatching: WatchEntry? {
        history.first { !$0.finished } ?? history.first
    }

    func entry(for dramaID: String) -> WatchEntry? {
        file.history.first { $0.drama.id == dramaID }
    }

    func load() {
        guard let data = try? Data(contentsOf: AppPaths.library),
              let decoded = try? decoder.decode(LibraryFile.self, from: data) else { return }
        var sanitized = decoded
        sanitized.history = decoded.history
            .filter { !$0.drama.id.isEmpty && $0.episode > 0 }
            .sorted { $0.updatedAt > $1.updatedAt }
        if sanitized.history.count > 200 {
            sanitized.history = Array(sanitized.history.prefix(200))
        }
        var seenFavorites = Set<String>()
        sanitized.favorites = decoded.favorites
            .filter { !$0.id.isEmpty && seenFavorites.insert($0.id).inserted }
        if sanitized.favorites.count > 200 {
            sanitized.favorites = Array(sanitized.favorites.prefix(200))
        }
        var seenChasing = Set<String>()
        sanitized.chasing = decoded.chasing
            .filter { !$0.drama.id.isEmpty && seenChasing.insert($0.drama.id).inserted }
        for index in sanitized.chasing.indices {
            if sanitized.chasing[index].notifiedEpisodes == 0, sanitized.chasing[index].lastKnownEpisodes > 0 {
                sanitized.chasing[index].notifiedEpisodes = sanitized.chasing[index].lastKnownEpisodes
            }
        }
        if sanitized.chasing.count > 200 {
            sanitized.chasing = Array(sanitized.chasing.prefix(200))
        }
        file = sanitized
    }

    func save() {
        do {
            try AppPaths.prepare()
            let data = try encoder.encode(file)
            let temporary = AppPaths.library.appendingPathExtension("tmp")
            try data.write(to: temporary, options: .atomic)
            _ = try FileManager.default.replaceItemAt(AppPaths.library, withItemAt: temporary)
        } catch {
            AppLog.library.error("写入本地库失败: \(error.localizedDescription, privacy: .public)")
        }
    }

    func record(
        drama: Drama,
        episode: Int,
        position: Double,
        duration: Double,
        updatedAt: Date = .now,
        countAsWatch: Bool = true
    ) {
        guard !drama.id.isEmpty, episode > 0 else { return }
        if let index = file.history.firstIndex(where: { $0.drama.id == drama.id }) {
            var entry = file.history[index]
            entry.drama = entry.drama.merged(with: drama)
            entry.episode = episode
            entry.position = max(position, 0)
            entry.duration = max(duration, 0)
            entry.updatedAt = updatedAt
            file.history[index] = entry
        } else if countAsWatch {
            file.history.insert(WatchEntry(
                drama: drama,
                episode: episode,
                position: max(position, 0),
                duration: max(duration, 0),
                updatedAt: updatedAt
            ), at: 0)
        }
        file.history.sort { $0.updatedAt > $1.updatedAt }
        if file.history.count > 200 {
            file.history = Array(file.history.prefix(200))
        }
        save()
    }

    func remove(dramaID: String) {
        file.history.removeAll { $0.drama.id == dramaID }
        save()
    }

    func mergeCloud(_ watches: [CloudWatch]) -> [WatchEntry] {
        var uploads: [WatchEntry] = []
        for watch in watches {
            if let index = file.history.firstIndex(where: { $0.drama.id == watch.drama.id }) {
                let local = file.history[index]
                if local.updatedAt >= watch.updatedAt {
                    uploads.append(local)
                } else {
                    var entry = local
                    entry.drama = local.drama.merged(with: watch.drama)
                    entry.episode = watch.episode
                    entry.position = watch.position
                    entry.duration = watch.duration
                    entry.updatedAt = watch.updatedAt
                    file.history[index] = entry
                }
            } else {
                file.history.append(WatchEntry(
                    drama: watch.drama,
                    episode: watch.episode,
                    position: watch.position,
                    duration: watch.duration,
                    updatedAt: watch.updatedAt
                ))
            }
        }
        file.history.sort { $0.updatedAt > $1.updatedAt }
        if file.history.count > 200 {
            file.history = Array(file.history.prefix(200))
        }
        save()
        return uploads
    }

    func rememberSearch(_ query: String) {
        let value = query.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !value.isEmpty else { return }
        file.recentSearches.removeAll { $0 == value }
        file.recentSearches.insert(value, at: 0)
        if file.recentSearches.count > 10 {
            file.recentSearches = Array(file.recentSearches.prefix(10))
        }
        save()
    }

    func clearSearches() {
        file.recentSearches = []
        save()
    }

    func clearHistory() {
        file.history = []
        save()
    }
}
