import Foundation

private extension KeyedDecodingContainer {
    func lenientString(_ key: Key) -> String {
        if let value = try? decodeIfPresent(String.self, forKey: key) { return value }
        if let value = try? decodeIfPresent(Int.self, forKey: key) { return String(value) }
        if let value = try? decodeIfPresent(Double.self, forKey: key) { return String(value) }
        return ""
    }

    func lenientInt(_ key: Key) -> Int {
        if let value = try? decodeIfPresent(Int.self, forKey: key) { return value }
        if let value = try? decodeIfPresent(Double.self, forKey: key) { return Int(value) }
        if let value = try? decodeIfPresent(String.self, forKey: key) { return Int(value) ?? 0 }
        return 0
    }

    func lenientBool(_ key: Key) -> Bool? {
        if let value = try? decodeIfPresent(Bool.self, forKey: key) { return value }
        if let value = try? decodeIfPresent(Int.self, forKey: key) { return value != 0 }
        return nil
    }
}

struct Drama: Codable, Hashable, Identifiable, Sendable {
    var id: String = ""
    var source: String = "hongguo"
    var sourceId: String = ""
    var sourceVideoId: String = ""
    var title: String = ""
    var detail: String = ""
    var cover: String = ""
    var episodes: Int = 0
    var category: String = ""
    var vip: Bool?
    var heat: String = ""
    var views: String = ""
    var onlineDate: String = ""
    var tags: [String] = []
    var releaseStatus: String = ""

    private enum CodingKeys: String, CodingKey {
        case id, source, sourceId, sourceVideoId, title, description, cover, episodes
        case category, vip, heat, views, onlineDate, tags, releaseStatus
    }

    init() {}

    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        id = try container.decodeIfPresent(String.self, forKey: .id) ?? ""
        source = try container.decodeIfPresent(String.self, forKey: .source) ?? "hongguo"
        sourceId = try container.decodeIfPresent(String.self, forKey: .sourceId) ?? ""
        sourceVideoId = try container.decodeIfPresent(String.self, forKey: .sourceVideoId) ?? ""
        title = try container.decodeIfPresent(String.self, forKey: .title) ?? ""
        detail = try container.decodeIfPresent(String.self, forKey: .description) ?? ""
        cover = try container.decodeIfPresent(String.self, forKey: .cover) ?? ""
        episodes = container.lenientInt(.episodes)
        category = try container.decodeIfPresent(String.self, forKey: .category) ?? ""
        vip = container.lenientBool(.vip)
        heat = container.lenientString(.heat)
        views = container.lenientString(.views)
        onlineDate = try container.decodeIfPresent(String.self, forKey: .onlineDate) ?? ""
        tags = (try? container.decodeIfPresent([String].self, forKey: .tags)) ?? []
        releaseStatus = try container.decodeIfPresent(String.self, forKey: .releaseStatus) ?? ""
    }

    func encode(to encoder: Encoder) throws {
        var container = encoder.container(keyedBy: CodingKeys.self)
        try container.encode(id, forKey: .id)
        try container.encode(source, forKey: .source)
        try container.encode(sourceId, forKey: .sourceId)
        try container.encode(sourceVideoId, forKey: .sourceVideoId)
        try container.encode(title, forKey: .title)
        try container.encode(detail, forKey: .description)
        try container.encode(cover, forKey: .cover)
        try container.encode(episodes, forKey: .episodes)
        try container.encode(category, forKey: .category)
        if let vip {
            try container.encode(vip, forKey: .vip)
        } else {
            try container.encodeNil(forKey: .vip)
        }
        try container.encode(heat, forKey: .heat)
        try container.encode(views, forKey: .views)
        try container.encode(onlineDate, forKey: .onlineDate)
        try container.encode(tags, forKey: .tags)
        try container.encode(releaseStatus, forKey: .releaseStatus)
    }

    var payload: [String: JSONValue] {
        [
            "metadataSchema": .int(1),
            "id": .string(id),
            "source": .string(source),
            "sourceId": .string(sourceId),
            "sourceVideoId": .string(sourceVideoId),
            "title": .string(title),
            "description": .string(detail),
            "cover": .string(cover),
            "episodes": .int(episodes),
            "category": .string(category),
            "vip": vip.map { JSONValue.bool($0) } ?? .null,
            "heat": .string(heat),
            "views": .string(views),
            "onlineDate": .string(onlineDate),
            "tags": .array(tags.map { .string($0) }),
            "releaseStatus": .string(releaseStatus),
        ]
    }

    var releaseLabel: String {
        switch releaseStatus {
        case "finished", "completed": return "已完结"
        case "ongoing": return "连载中"
        case "upcoming": return "待上线"
        case "released": return "已上线"
        default: return "状态未知"
        }
    }

    var episodeLabel: String {
        episodes > 0 ? "共 \(episodes) 集" : "集数未知"
    }

    var canChase: Bool {
        switch releaseStatus {
        case "finished", "completed", "upcoming": return false
        default: return true
        }
    }

    func merged(with fresh: Drama) -> Drama {
        guard id == fresh.id else { return fresh }
        var result = self
        let generic: Set<String> = ["短剧", "真人剧", "漫剧", "AI剧", "AI 剧", "AI短剧", "AI 短剧", "AI漫剧", "AI 漫剧"]
        if fresh.source.isEmpty == false { result.source = fresh.source }
        if fresh.sourceId.isEmpty == false { result.sourceId = fresh.sourceId }
        if fresh.sourceVideoId.isEmpty == false { result.sourceVideoId = fresh.sourceVideoId }
        if fresh.title.isEmpty == false && fresh.title != "短剧" { result.title = fresh.title }
        if fresh.detail.isEmpty == false { result.detail = fresh.detail }
        if fresh.cover.isEmpty == false { result.cover = fresh.cover }
        if fresh.episodes > 0 { result.episodes = fresh.episodes }
        if fresh.category.isEmpty == false &&
            !(generic.contains(fresh.category) && !category.isEmpty && !generic.contains(category)) {
            result.category = fresh.category
        }
        if let vip = fresh.vip { result.vip = vip }
        if fresh.heat.isEmpty == false { result.heat = fresh.heat }
        if fresh.views.isEmpty == false { result.views = fresh.views }
        if fresh.onlineDate.isEmpty == false { result.onlineDate = fresh.onlineDate }
        if fresh.tags.isEmpty == false { result.tags = fresh.tags }
        if fresh.releaseStatus.isEmpty == false && fresh.releaseStatus != "unknown" {
            result.releaseStatus = fresh.releaseStatus
        }
        return result
    }
}

struct SeasonEntry: Identifiable, Hashable, Sendable {
    var number: Int
    var unit: String
    var playable: Bool
    var drama: Drama

    var id: String { drama.id }
    var label: String { "第\(number)\(unit)" }

    static func decode(_ value: JSONValue) -> SeasonEntry? {
        guard let object = value.object else { return nil }
        let number = object["number"]?.int ?? 0
        let unit = object["unit"]?.string ?? ""
        guard number > 0, unit == "季" || unit == "部" else { return nil }
        guard let encoded = try? JSONEncoder().encode(object["drama"] ?? .object([:])),
              let drama = try? JSONDecoder().decode(Drama.self, from: encoded),
              drama.id.isEmpty == false else { return nil }
        return SeasonEntry(number: number, unit: unit, playable: object["playable"]?.bool ?? true, drama: drama)
    }
}

struct Episode: Identifiable, Hashable, Sendable {
    var raw: [String: JSONValue]
    var id: String
    var title: String
    var number: Int
    var vip: Bool

    init(raw: [String: JSONValue], fallback: Int) {
        self.raw = raw
        id = raw["id"]?.string ?? ""
        let current = raw["currentEpisode"]?.int ?? 0
        let resolved = current > 0 ? current : fallback
        number = resolved
        let rawTitle = raw["title"]?.string ?? ""
        title = rawTitle.isEmpty ? "第\(resolved)集" : rawTitle
        vip = raw["vip"]?.bool ?? false
    }
}

struct DramaDetail: Sendable {
    var drama: Drama
    var episodes: [Episode]
    var warning: String

    static func decode(_ value: JSONValue) throws -> DramaDetail {
        guard let object = value.object else {
            throw CoreFailure("剧集详情格式无效")
        }
        let drama = try JSONDecoder().decode(Drama.self, from: JSONEncoder().encode(object["drama"] ?? .object([:])))
        let rows = object["chapters"]?.array ?? []
        let episodes = rows.enumerated().map { index, row in
            Episode(raw: row.object ?? [:], fallback: index + 1)
        }
        return DramaDetail(drama: drama, episodes: episodes, warning: object["warning"]?.string ?? "")
    }
}

struct CatalogPage: Sendable {
    var items: [Drama] = []
    var hasMore = false
    var warning = ""
    var page = 1
    var fresh = false
    var localSearch = false

    static func decode(_ value: JSONValue) throws -> CatalogPage {
        guard let object = value.object else { return CatalogPage() }
        var page = CatalogPage()
        page.items = (object["items"]?.array ?? []).compactMap { row in
            try? JSONDecoder().decode(Drama.self, from: JSONEncoder().encode(row))
        }
        page.hasMore = object["hasMore"]?.bool ?? false
        page.warning = object["warning"]?.string ?? ""
        page.page = object["page"]?.int ?? 1
        page.fresh = object["fresh"]?.bool ?? false
        page.localSearch = object["localSearch"]?.bool ?? false
        return page
    }
}

struct CoreCategory: Identifiable, Hashable, Sendable {
    var id = ""
    var name = "全部"

    static func decode(_ value: JSONValue) -> CoreCategory? {
        guard let object = value.object else { return nil }
        let name = object["name"]?.string ?? ""
        guard !name.isEmpty else { return nil }
        let id = object["id"]?.string ?? object["id"]?.int.map(String.init) ?? ""
        return CoreCategory(id: id, name: name)
    }
}

struct PlaybackPlan: Sendable {
    var url = ""
    var headers: [String: String] = [:]
    var decryptionKey = ""
    var quality = 0
    var qualities: [Int] = []
    var session = ""
    var danmakuId = ""
    var prefetchedBytes = 0
    var expiresAt = 0
    var routeIndex = 0
    var routeCount = 1
    var local = false

    var hasAlternative: Bool { !session.isEmpty && routeIndex + 1 < routeCount }

    var mediaURL: URL? {
        if url.hasPrefix("/") {
            return URL(fileURLWithPath: url)
        }
        if url.hasPrefix("file://") {
            return URL(string: url)
        }
        return URL(string: url)
    }

    static func decode(_ value: JSONValue) -> PlaybackPlan {
        let object = value.object ?? [:]
        var plan = PlaybackPlan()
        plan.url = object["url"]?.string ?? ""
        plan.local = object["local"]?.bool ?? false
        plan.headers = (object["headers"]?.object ?? [:]).compactMapValues { $0.string }
        plan.decryptionKey = object["decryptionKey"]?.string ?? ""
        plan.quality = object["quality"]?.int ?? 0
        plan.qualities = ((object["qualities"]?.array ?? []).compactMap { $0.int }).sorted(by: >)
        plan.session = object["session"]?.string ?? ""
        plan.danmakuId = object["danmakuId"]?.string ?? ""
        plan.prefetchedBytes = object["prefetchedBytes"]?.int ?? 0
        plan.expiresAt = object["expiresAt"]?.int ?? 0
        plan.routeIndex = object["routeIndex"]?.int ?? 0
        let routeCount = object["routeCount"]?.int ?? 1
        plan.routeCount = routeCount > 0 ? routeCount : 1
        return plan
    }
}

struct DownloadJob: Identifiable, Sendable {
    var id = ""
    var drama = Drama()
    var episode: Episode
    var state = "failed"
    var bytes = 0
    var total = 0
    var progress: Double = 0
    var quality = 0
    var actualQuality = 0
    var error = ""
    var created = 0
    var revision = 0
    var archived = false

    init(episode: Episode = Episode(raw: [:], fallback: 1)) {
        self.episode = episode
    }

    var completed: Bool { state == "completed" }
    var active: Bool { state == "queued" || state == "downloading" }
    var resumable: Bool { state == "paused" || state == "failed" }

    var stateLabel: String {
        switch state {
        case "queued": return "等待下载"
        case "downloading": return "正在下载"
        case "paused": return "已暂停"
        case "failed": return "下载失败"
        case "completed": return "已下载"
        case "removing": return "正在取消"
        default: return "等待更新"
        }
    }

    static func decode(_ value: JSONValue) -> DownloadJob? {
        guard let object = value.object, let dramaValue = object["drama"] else { return nil }
        guard let drama = try? JSONDecoder().decode(Drama.self, from: JSONEncoder().encode(dramaValue)) else { return nil }
        var job = DownloadJob(episode: Episode(raw: object["chapter"]?.object ?? [:], fallback: object["index"]?.int ?? 1))
        job.id = object["id"]?.string ?? ""
        job.drama = drama
        job.state = object["state"]?.string ?? "failed"
        job.bytes = object["bytes"]?.int ?? 0
        job.total = object["total"]?.int ?? 0
        job.progress = min(max(object["progress"]?.double ?? 0, 0), 1)
        job.quality = object["quality"]?.int ?? 0
        job.actualQuality = object["actualQuality"]?.int ?? 0
        job.error = object["error"]?.string ?? ""
        job.created = object["created"]?.int ?? 0
        job.revision = object["revision"]?.int ?? 0
        job.archived = object["archived"]?.bool ?? false
        return job
    }
}

struct DanmakuPage: Sendable {
    var episodeId = ""
    var startMs = 0
    var nextMs = 0
    var items: [DanmakuItem] = []
}

struct DanmakuItem: Identifiable, Hashable, Sendable {
    var id: String
    var text: String
    var timeMs: Int
}

struct StorageInfo: Sendable {
    var directory = ""
    var bytes: Int64 = 0
    var files = 0
    var free: Int64 = 0

    var usedLabel: String {
        ByteCountFormatter.string(fromByteCount: bytes, countStyle: .file)
    }

    var freeLabel: String {
        ByteCountFormatter.string(fromByteCount: free, countStyle: .file)
    }

    static func decode(_ value: JSONValue) -> StorageInfo {
        var info = StorageInfo()
        info.directory = value["directory"]?.string ?? ""
        info.bytes = Int64(value["bytes"]?.int ?? 0)
        info.files = value["files"]?.int ?? 0
        info.free = Int64(value["free"]?.int ?? 0)
        return info
    }
}

struct BuildInfo: Sendable {
    var version = ""
    var standalone = false
    var allSources = false
}

struct HongguoAccount: Sendable {
    var loggedIn = false
    var name = ""
    var mobile = ""
    var uid = ""
    var avatar = ""

    static func decode(_ value: JSONValue) -> HongguoAccount {
        var account = HongguoAccount()
        account.loggedIn = value["loggedIn"]?.bool ?? false
        account.name = value["name"]?.string ?? ""
        account.mobile = value["mobile"]?.string ?? ""
        account.uid = value["uid"]?.string ?? ""
        account.avatar = value["avatar"]?.string ?? ""
        return account
    }
}

struct QRSession: Sendable {
    var status = "waiting"
    var token = ""
    var image = ""
    var url = ""
}

struct CloudWatch: Sendable {
    var drama: Drama
    var episode: Int
    var position: Double
    var duration: Double
    var updatedAt: Date
}
