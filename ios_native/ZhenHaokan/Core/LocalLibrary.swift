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
    var recentSearches: [String] = []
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
