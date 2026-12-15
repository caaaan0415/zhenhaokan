import Foundation

final class CoreAPI: @unchecked Sendable {
    static let shared = CoreAPI()

    private let client = CoreClient.shared
    private let lock = NSLock()
    private var readSequence = 0
    private var playbackSequence = Int(Date().timeIntervalSince1970 * 1000)
    private let owner = "native-\(UUID().uuidString)"

    private func nextRead(scope: String = "") -> (session: String, sequence: Int) {
        lock.lock()
        readSequence += 1
        let value = readSequence
        lock.unlock()
        return (scope.isEmpty ? owner : "\(owner):\(scope)", value)
    }

    private func nextPlayback() -> Int {
        lock.lock()
        playbackSequence += 1
        let value = playbackSequence
        lock.unlock()
        return value
    }

    func initialize(directory: String) async throws -> BuildInfo {
        let data = try await client.request([
            "action": .string("initialize"),
            "directory": .string(directory),
        ])
        var info = BuildInfo()
        info.version = data["version"]?.string ?? ""
        info.standalone = data["standalone"]?.bool ?? false
        info.allSources = data["allSources"]?.bool ?? false
        return info
    }

    func catalog(
        source: String,
        page: Int = 1,
        query: String = "",
        category: String = "",
        force: Bool = false
    ) async throws -> CatalogPage {
        let read = nextRead()
        let data = try await client.request([
            "action": .string("catalog"),
            "source": .string(source),
            "page": .int(page),
            "query": .string(query),
            "category": .string(category),
            "force": .bool(force),
            "session": .string(read.session),
            "sequence": .int(read.sequence),
        ], cancelOnTimeout: true)
        return try CatalogPage.decode(data)
    }

    func cached(source: String, category: String = "") async throws -> CatalogPage {
        let data = try await client.request([
            "action": .string("cached"),
            "source": .string(source),
            "category": .string(category),
        ])
        return try CatalogPage.decode(data)
    }

    func categories(source: String, force: Bool = false) async throws -> [CoreCategory] {
        let read = nextRead()
        let data = try await client.request([
            "action": .string("categories"),
            "source": .string(source),
            "force": .bool(force),
            "session": .string(read.session),
            "sequence": .int(read.sequence),
        ], cancelOnTimeout: true)
        return (data["items"]?.array ?? []).compactMap(CoreCategory.decode)
    }

    func detail(_ drama: Drama) async throws -> DramaDetail {
        let data = try await client.request([
            "action": .string("detail"),
            "drama": .object(drama.payload),
        ])
        return try DramaDetail.decode(data)
    }

    func seasons(_ drama: Drama) async throws -> [SeasonEntry] {
        let data = try await client.request([
            "action": .string("seasons"),
            "drama": .object(drama.payload),
        ], timeout: 12)
        return (data["items"]?.array ?? []).compactMap(SeasonEntry.decode)
    }

    func resolve(_ drama: Drama, episode: Episode, quality: Int = 0) async throws -> PlaybackPlan {
        let sequence = nextPlayback()
        let data = try await client.request([
            "action": .string("resolve"),
            "drama": .object(drama.payload),
            "chapter": .object(episode.raw),
            "index": .int(episode.number),
            "quality": .int(quality),
            "sequence": .int(sequence),
        ])
        return PlaybackPlan.decode(data)
    }

    func preload(_ drama: Drama, episode: Episode, quality: Int = 0) async throws -> PlaybackPlan {
        let read = nextRead(scope: "preload")
        let data = try await client.request([
            "action": .string("preload"),
            "drama": .object(drama.payload),
            "chapter": .object(episode.raw),
            "index": .int(episode.number),
            "quality": .int(quality),
            "session": .string(read.session),
            "sequence": .int(read.sequence),
        ])
        return PlaybackPlan.decode(data)
    }

    func fallback(_ plan: PlaybackPlan) async throws -> PlaybackPlan {
        let sequence = nextPlayback()
        let data = try await client.request([
            "action": .string("fallback"),
            "session": .string(plan.session),
            "sequence": .int(sequence),
        ])
        return PlaybackPlan.decode(data)
    }

    func cancelPlayback() async {
        let sequence = nextPlayback()
        _ = try? await client.request([
            "action": .string("cancelPlayback"),
            "sequence": .int(sequence),
        ], timeout: 10)
    }

    func release(_ session: String) async {
        guard !session.isEmpty else { return }
        _ = try? await client.request([
            "action": .string("release"),
            "session": .string(session),
        ], timeout: 10)
    }

    func resetNetwork() async {
        _ = try? await client.request(["action": .string("resetNetwork")], timeout: 10)
    }

    struct CoverInfo: Sendable {
        var path = ""
        var heic = false
    }

    func cover(_ drama: Drama, force: Bool = false) async throws -> CoverInfo {
        let data = try await client.request([
            "action": .string("cover"),
            "drama": .object(drama.payload),
            "force": .bool(force),
        ])
        var info = CoverInfo()
        info.path = data["path"]?.string ?? ""
        info.heic = data["heic"]?.bool ?? false
        return info
    }

    func prepareCover(_ drama: Drama) async throws -> CoverInfo {
        let data = try await client.request([
            "action": .string("prepareCover"),
            "drama": .object(drama.payload),
        ])
        var info = CoverInfo()
        info.path = data["path"]?.string ?? ""
        info.heic = data["heic"]?.bool ?? false
        return info
    }

    func recommendations(genre: String, more: Bool = false, force: Bool = false) async throws -> CatalogPage {
        let read = nextRead()
        let data = try await client.request([
            "action": .string("recommendations"),
            "category": .string(genre),
            "command": .string(more ? "more" : ""),
            "force": .bool(force),
            "session": .string(read.session),
            "sequence": .int(read.sequence),
        ], cancelOnTimeout: true)
        return try CatalogPage.decode(data)
    }

    func suggestions(_ query: String) async throws -> [String] {
        let read = nextRead()
        let data = try await client.request([
            "action": .string("suggestions"),
            "query": .string(query),
            "session": .string(read.session),
            "sequence": .int(read.sequence),
        ])
        return (data["items"]?.array ?? []).compactMap { $0.string }
    }

    func danmaku(plan: PlaybackPlan, startMs: Int, durationMs: Int) async throws -> DanmakuPage {
        let read = nextRead(scope: "danmaku")
        let data = try await client.request([
            "action": .string("danmaku"),
            "playbackSession": .string(plan.session),
            "startMs": .int(startMs),
            "durationMs": .int(durationMs),
            "session": .string(read.session),
            "sequence": .int(read.sequence),
        ], timeout: 15)
        guard data["episodeId"]?.string == plan.danmakuId,
              data["startMs"]?.int == startMs,
              let next = data["nextMs"]?.int,
              next > startMs,
              next <= max(durationMs, startMs + 1),
              let rows = data["items"]?.array else {
            throw CoreFailure("弹幕分集或时间范围不符")
        }
        var seen = Set<String>()
        var items: [DanmakuItem] = []
        for row in rows.prefix(90) {
            guard let item = row.object,
                  let id = item["id"]?.string, !id.isEmpty, id.count <= 120,
                  let text = item["text"]?.string,
                  let time = item["timeMs"]?.int,
                  time >= startMs, time < next, !seen.contains(id) else { continue }
            let cleaned = text
                .replacingOccurrences(of: "\\p{Cc}", with: " ", options: .regularExpression)
                .trimmingCharacters(in: .whitespacesAndNewlines)
            guard !cleaned.isEmpty else { continue }
            seen.insert(id)
            items.append(DanmakuItem(id: id, text: cleaned, timeMs: time))
        }
        items.sort { $0.timeMs < $1.timeMs }
        return DanmakuPage(episodeId: plan.danmakuId, startMs: startMs, nextMs: next, items: items)
    }

    func downloads() async throws -> [DownloadJob] {
        let data = try await client.request(["action": .string("downloads")])
        return (data["jobs"]?.array ?? []).compactMap { DownloadJob.decode($0) }
    }

    func enqueueDownloads(_ detail: DramaDetail, episodes: [Episode], quality: Int = 0, force: Bool = false) async throws -> Int {
        let entries = episodes.map { episode in
            JSONValue.object(["chapter": .object(episode.raw), "index": .int(episode.number)])
        }
        let data = try await client.request([
            "action": .string("enqueueDownloads"),
            "drama": .object(detail.drama.payload),
            "quality": .int(quality),
            "force": .bool(force),
            "entries": .array(entries),
        ])
        return data["added"]?.int ?? 0
    }

    func controlDownloads(_ command: String, id: String = "") async throws {
        _ = try await client.request([
            "action": .string("controlDownloads"),
            "command": .string(command),
            "jobId": .string(id),
        ])
    }

    func storage() async throws -> StorageInfo {
        StorageInfo.decode(try await client.request(["action": .string("storage")]))
    }

    func localPlayback(_ drama: Drama, episode: Episode) async throws -> PlaybackPlan? {
        let data = try await client.request([
            "action": .string("localPlayback"),
            "drama": .object(drama.payload),
            "index": .int(episode.number),
        ])
        let plan = PlaybackPlan.decode(data)
        return plan.url.isEmpty ? nil : plan
    }

    func hongguoAccount() async throws -> HongguoAccount {
        HongguoAccount.decode(try await client.request(["action": .string("hongguoAccount")]))
    }

    func hongguoSendCode(_ mobile: String) async throws {
        _ = try await client.request([
            "action": .string("hongguoSendCode"),
            "query": .string(mobile),
        ])
    }

    func hongguoSmsLogin(mobile: String, code: String) async throws -> HongguoAccount {
        let data = try await client.request([
            "action": .string("hongguoSmsLogin"),
            "query": .string(mobile),
            "command": .string(code),
        ])
        return HongguoAccount.decode(data)
    }

    func hongguoQrStart() async throws -> QRSession {
        let data = try await client.request(["action": .string("hongguoQrStart")])
        var session = QRSession()
        session.status = data["status"]?.string ?? "waiting"
        session.token = data["token"]?.string ?? ""
        session.image = data["image"]?.string ?? ""
        session.url = data["url"]?.string ?? ""
        return session
    }

    func hongguoQrPoll(token: String) async throws -> (QRSession, HongguoAccount?) {
        let data = try await client.request([
            "action": .string("hongguoQrPoll"),
            "query": .string(token),
        ])
        var session = QRSession()
        session.status = data["status"]?.string ?? "waiting"
        session.token = data["token"]?.string ?? token
        session.image = data["image"]?.string ?? ""
        session.url = data["url"]?.string ?? ""
        let account = session.status == "confirmed" ? HongguoAccount.decode(data) : nil
        return (session, account)
    }

    func hongguoLogout() async throws -> HongguoAccount {
        HongguoAccount.decode(try await client.request(["action": .string("hongguoLogout")]))
    }

    func hongguoLibrary(kind: String, page: Int = 1) async throws -> CatalogPage {
        let action: String
        switch kind {
        case "history": action = "hongguoHistory"
        case "favorites": action = "hongguoFavorites"
        case "likes": action = "hongguoLikes"
        case "reservations": action = "hongguoReservations"
        default: throw CoreFailure("不支持的红果列表")
        }
        let data = try await client.request([
            "action": .string(action),
            "page": .int(page),
        ])
        return try CatalogPage.decode(data)
    }

    func hongguoCommand(kind: String, command: String, drama: Drama) async throws {
        let action: String
        switch kind {
        case "favorites": action = "hongguoFavorite"
        case "likes": action = "hongguoLike"
        case "reservations": action = "hongguoReservation"
        default: throw CoreFailure("不支持的红果操作")
        }
        _ = try await client.request([
            "action": .string(action),
            "command": .string(command),
            "drama": .object(drama.payload),
        ])
    }

    private actor ProgressQueue {
        private var latest: [String: Date] = [:]
        private var tails: [String: Task<Void, Never>] = [:]

        func submit(_ key: String, at date: Date, send: @escaping @Sendable () async throws -> Void) async {
            if let existing = latest[key], date <= existing { return }
            latest[key] = date
            let previous = tails[key]
            let task = Task {
                await previous?.value
                for attempt in 0...1 {
                    guard latest[key] == date else { return }
                    do {
                        try await send()
                        return
                    } catch {
                        if attempt == 0 { try? await Task.sleep(for: .seconds(2)) }
                        else {
                            if latest[key] == date { latest[key] = nil }
                            PlayerDiagnostics.log("progress upload failed")
                        }
                    }
                }
            }
            tails[key] = task
            await task.value
            if tails[key] == task { tails[key] = nil }
        }
    }

    private static let progressQueue = ProgressQueue()

    func reportProgress(_ drama: Drama, episode: Int, position: Double, duration: Double, updatedAt: Date = .now) async {
        guard drama.source == "hongguo" else { return }
        let transport = client
        await Self.progressQueue.submit(drama.id, at: updatedAt) {
            _ = try await transport.request([
                "action": .string("hongguoProgress"),
                "drama": .object(drama.payload),
                "index": .int(episode),
                "startMs": .int(Int((position * 1000).rounded())),
                "durationMs": .int(Int((duration * 1000).rounded())),
                "updatedAt": .int(Int(updatedAt.timeIntervalSince1970 * 1000)),
            ], timeout: 15)
        }
    }

    func historySync() async throws -> [CloudWatch] {
        let data = try await client.request(["action": .string("hongguoHistorySync")], timeout: 30)
        guard data["loggedIn"]?.bool == true else { return [] }
        var result: [CloudWatch] = []
        for row in data["items"]?.array ?? [] {
            guard let object = row.object,
                  let dramaValue = object["drama"],
                  let drama = try? JSONDecoder().decode(Drama.self, from: JSONEncoder().encode(dramaValue)),
                  !drama.id.isEmpty, !drama.title.isEmpty, drama.title != drama.sourceId,
                  let updated = object["updatedAt"]?.int, updated > 0 else { continue }
            let episode = max(object["episode"]?.int ?? 1, 1)
            result.append(CloudWatch(
                drama: drama,
                episode: episode,
                position: object["position"]?.double ?? 0,
                duration: object["duration"]?.double ?? 0,
                updatedAt: Date(timeIntervalSince1970: Double(updated) / 1000)
            ))
        }
        return result
    }
}
