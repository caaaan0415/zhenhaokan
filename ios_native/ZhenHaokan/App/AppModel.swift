import Observation
import SwiftUI

enum AppTab: Hashable {
    case discover
    case library
    case downloads
}

enum AppSheet: Identifiable {
    case account
    case settings
    case detail(Drama)

    var id: String {
        switch self {
        case .account: return "account"
        case .settings: return "settings"
        case .detail(let drama): return "detail-\(drama.id)"
        }
    }
}

@MainActor
@Observable
final class AppModel {
    enum Phase {
        case launching
        case ready
        case failed(String)
    }

    let api = CoreAPI.shared
    let library = LocalLibrary()
    let toast = ToastCenter()
    let reservations = ReservationCenter()
    let chase = ChaseCenter()
    let fold = FoldState()
    var settings: AppSettings {
        didSet { library.settings = settings }
    }
    private(set) var libraryRevision = 0
    var playerFullscreen = false
    var phase: Phase = .launching
    var build = BuildInfo()
    var account = HongguoAccount()
    var selectedTab: AppTab = .discover
    var playbackTab: AppTab = .discover
    var cachedHuangguo: [String: [Drama]] = [:]
    enum SourceMatch {
        case found(Drama)
        case none
    }
    var sourceMatches: [String: [SourceGroup: SourceMatch]] = [:]
    private var sourcePrefetching: Set<String> = []
    var player: PlayerSession?
    var busy: String?
    var sheet: AppSheet?
    var searchSheet = false

    var accountSheet: Bool {
        get { if case .account = sheet { return true }; return false }
        set {
            if newValue {
                sheet = .account
            } else if case .account = sheet {
                sheet = nil
            }
        }
    }

    var settingsSheet: Bool {
        get { if case .settings = sheet { return true }; return false }
        set {
            if newValue {
                sheet = .settings
            } else if case .settings = sheet {
                sheet = nil
            }
        }
    }

    var detailDrama: Drama? {
        get { if case .detail(let drama) = sheet { return drama }; return nil }
        set {
            if let newValue {
                sheet = .detail(newValue)
            } else if case .detail = sheet {
                sheet = nil
            }
        }
    }

    init() {
        settings = library.settings
    }

    func touchLibrary() {
        libraryRevision &+= 1
    }

    var sourceID = SourceChannel.hongguo.sourceID
    var channelsUnlocked = false
    var showChannelPassword = false

    var currentSourceID: String {
        get { sourceID }
        set {
            sourceID = newValue
            guard settings.source != newValue else { return }
            var next = settings
            next.source = newValue
            settings = next
        }
    }

    var currentGroup: SourceGroup {
        SourceGroup.group(for: sourceID)
    }

    var currentChannel: SourceChannel {
        SourceChannel.channel(for: sourceID) ?? .hongguo
    }

    var visibleHistory: [WatchEntry] {
        _ = libraryRevision
        return library.history.filter { channelsUnlocked || $0.drama.source == "hongguo" }
    }

    var visibleLocalFavorites: [Drama] {
        _ = libraryRevision
        return library.favorites.filter { channelsUnlocked || $0.source == "hongguo" }
    }

    var visibleChasing: [Drama] {
        _ = libraryRevision
        return library.chasing.map(\.drama).filter { channelsUnlocked || $0.source == "hongguo" }
    }

    var cloudFavoriteIDs: Set<String> = []
    private var cloudFavoritesLoaded = false
    private var cloudFavoritesBusy = false

    func refreshCloudFavorites() async {
        guard account.loggedIn else {
            cloudFavoriteIDs = []
            cloudFavoritesLoaded = false
            return
        }
        var ids = Set<String>()
        var page = 1
        var loaded = false
        while page <= 20 {
            guard let result = try? await api.hongguoLibrary(kind: "favorites", page: page) else { break }
            loaded = true
            ids.formUnion(result.items.map(\.id))
            guard result.hasMore else { break }
            page += 1
        }
        cloudFavoriteIDs = ids
        cloudFavoritesLoaded = loaded
    }

    func ensureCloudFavorites() async {
        guard account.loggedIn, !cloudFavoritesLoaded, !cloudFavoritesBusy else { return }
        cloudFavoritesBusy = true
        defer { cloudFavoritesBusy = false }
        await refreshCloudFavorites()
    }

    func syncChaseShelf() async {
        guard account.loggedIn else { return }
        var shelf: [Drama] = []
        var page = 1
        while page <= 5 {
            guard let result = try? await api.hongguoLibrary(kind: "favorites", page: page) else { break }
            shelf.append(contentsOf: result.items)
            guard result.hasMore else { break }
            page += 1
        }
        guard library.mergeChaseShelf(shelf) else { return }
        touchLibrary()
    }

    var continueWatching: WatchEntry? {
        let entries = visibleHistory
        return entries.first { !$0.finished } ?? entries.first
    }

    func start() async {
        phase = .launching
        do {
            try AppPaths.prepare()
            let info = try await api.initialize(directory: AppPaths.core.path)
            guard info.allSources else {
                phase = .failed("本地核心不是全站源版本。请用 python3 scripts/build_ios_native.py 重新构建后再安装。")
                return
            }
            build = info
            sourceID = SourceChannel.hongguo.sourceID
            channelsUnlocked = false
            if settings.source != sourceID {
                var next = settings
                next.source = sourceID
                settings = next
            }
            phase = .ready
            await loadCachedSources()
            await refreshAccount()
            await reservations.check(app: self)
            await chase.check(app: self)
            Task { await FFmpegDecoder.decryptCompletedDownloads() }
        } catch {
            phase = .failed(error.localizedDescription)
        }
    }

    func loadCachedSources() async {
        for group in SourceGroup.allCases where !group.supportsOnlineSearch {
            for source in group.sourceIDs {
                if let page = try? await api.cached(source: source) {
                    cachedHuangguo[source] = page.items
                }
            }
        }
    }

    func refreshAccount() async {
        do {
            account = try await api.hongguoAccount()
        } catch {
            account = HongguoAccount()
        }
    }

    func applyLogin(_ account: HongguoAccount) {
        self.account = account
        guard account.loggedIn else {
            cloudFavoriteIDs = []
            cloudFavoritesLoaded = false
            return
        }
        Task { await reservations.check(app: self) }
        Task { await refreshCloudFavorites() }
        Task { await syncChaseShelf() }
    }

    func setChannel(_ channel: SourceChannel) {
        guard channelsUnlocked || channel == .hongguo else {
            showChannelPassword = true
            return
        }
        guard sourceID != channel.sourceID else { return }
        currentSourceID = channel.sourceID
        toast.show("已切换到\(channel.title)")
    }

    @discardableResult
    func unlockChannels(_ password: String) -> Bool {
        let value = password.trimmingCharacters(in: .whitespacesAndNewlines)
        guard value == "0415" else {
            toast.show("密码不正确", style: .error)
            return false
        }
        channelsUnlocked = true
        toast.show("已解锁其他频道", style: .success)
        Task { await chase.check(app: self, force: true) }
        return true
    }

    func play(_ drama: Drama, episode: Int? = nil, position: Double? = nil, localOnly: Bool = false) {
        let entry = library.entry(for: drama.id)
        let targetEpisode = episode ?? entry?.episode ?? 1
        let targetPosition = position ?? (episode == nil ? entry?.position : nil)
        playbackTab = selectedTab
        player = PlayerSession(
            drama: drama,
            episodeNumber: max(1, targetEpisode),
            startPosition: max(0, targetPosition ?? 0),
            localOnly: localOnly
        )
    }

    func closePlayer() {
        player = nil
    }

    @discardableResult
    func requireLogin() -> Bool {
        if account.loggedIn { return true }
        toast.show("请先登录红果账号", style: .info)
        accountSheet = true
        return false
    }

    func switchSource(for drama: Drama, to group: SourceGroup, episode: Int?, position: Double?) async {
        await SourceSwitcher.open(drama: drama, group: group, app: self, episode: episode, position: position)
    }

    func prefetchSourceMatches(for drama: Drama) {
        guard channelsUnlocked else { return }
        guard !drama.id.isEmpty, !sourcePrefetching.contains(drama.id) else { return }
        sourcePrefetching.insert(drama.id)
        let title = drama.title
        Task {
            defer { sourcePrefetching.remove(drama.id) }
            for group in [SourceGroup.dsd, .huangguo] where !group.sourceIDs.contains(drama.source) {
                var matches: [Drama] = []
                if !group.supportsOnlineSearch {
                    if let cached = SourceSwitcher.cachedMatch(for: drama, in: group, app: self) {
                        matches = [cached]
                    }
                } else {
                    for source in group.sourceIDs {
                        if let page = try? await api.catalog(source: source, query: title),
                           let match = TitleMatcher.best(in: page.items, title: title) {
                            matches.append(match)
                            break
                        }
                    }
                }
                sourceMatches[drama.id, default: [:]][group] = matches.first.map(SourceMatch.found) ?? SourceMatch.none
            }
        }
    }

    func knownMatch(for drama: Drama, group: SourceGroup) -> SourceMatch? {
        sourceMatches[drama.id]?[group]
    }
}
