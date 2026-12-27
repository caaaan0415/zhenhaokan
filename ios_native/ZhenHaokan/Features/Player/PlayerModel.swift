import AVFoundation
import Foundation
import SwiftUI

#if os(iOS)
import MediaPlayer
import UIKit
#else
import AppKit
#endif

enum PlayerState {
    case loading
    case playing
    case paused
    case buffering
    case ended
    case failed
}

enum VideoAspect {
    case fit
    case fill

    var gravity: AVLayerVideoGravity {
        self == .fit ? .resizeAspect : .resizeAspectFill
    }
}

@MainActor
@Observable
final class PlayerModel {
    let app: AppModel
    var drama: Drama
    var detail: DramaDetail?
    var episodes: [Episode] = []
    var episodeNumber: Int
    var startPosition: Double
    var localOnly: Bool

    var plan: PlaybackPlan?
    var state: PlayerState = .loading
    var error: String?
    var position: Double = 0
    var duration: Double = 0
    var rate: Double = 1
    private var longPressSpeedBackup: Double?
    var quality: Int
    var qualities: [Int] = []
    var autoNext: Bool
    var danmakuOn: Bool
    var danmakuItems: [DanmakuItem] = []
    var controlsVisible = true
    var seasons: [SeasonEntry] = []
    var favorited = false
    var favoriteBusy = false
    var reserveBusy = false
    var successorBusy = false
    var successorCountdown: Int? = nil
    private var countdownTask: Task<Void, Never>?
    private var successorPending = false
    var showEpisodes = false
    var showSources = false
    var showPicture = false
    var aspect: VideoAspect = .fit
    var isPiPActive = false
    var isFullscreen = false
    var loadingMessage = ""
    var volume: Double = 1
    var volumeHudVisible = false

    let player = AVPlayer()

    private var generation = 0
    private var loadTask: Task<Void, Never>?
    private var volumeDragStart: Double?
    private var volumeDragHeight: CGFloat = 1
    private var volumeHudTask: Task<Void, Never>?
    var seekHudVisible = false
    var seekHudPosition: Double = 0
    private var seekDragStart: Double?
    private var seekDragOrigin: Double = 0
    private var seekDragWidth: CGFloat = 1
    #if os(iOS)
    let systemVolume = SystemVolumeBridge()
    #endif
    private var timeObserver: Any?
    private var endObserver: NSObjectProtocol?
    private var failObserver: NSObjectProtocol?
    private var statusObservation: NSKeyValueObservation?
    private var itemStatusObservation: NSKeyValueObservation?
    private var loadWatchdog: Task<Void, Never>?
    private var danmakuPages: [Int: DanmakuPage] = [:]
    private var danmakuTask: Task<Void, Never>?
    private var danmakuLastLoad = Date.distantPast
    private var danmakuFailureReported = false
    private var lastPersist = Date.distantPast
    private var lastCloudReport = Date.distantPast
    private var closed = false
    private var fallbackAttempts = 0
    private let pictureBox = PictureFilterBox(PictureAdjustments())
    private struct PreparedEpisode {
        var episode: Int
        var quality: Int
        var plan: PlaybackPlan
        var item: AVPlayerItem
    }

    private var preloadTask: Task<Void, Never>?
    private var preloaded: PreparedEpisode?
    private var seasonsLoadedFor = ""
    private var seasonsFetchID = ""
    private var interruptionObserver: NSObjectProtocol?
    private var routeObserver: NSObjectProtocol?
    private var wasPlayingBeforeInterruption = false
    private var resumeOnForeground = false
    private var backgrounded = false
    private var wantsPlayback = false
    private var handoffPending = false
    private var handoffDeadline = Date.distantPast
    private var handoffGeneration = 0
    private var handoffTask: Task<Void, Never>?
    #if os(iOS)
    private var handoffBackgroundHold: PlaybackBackgroundHold?
    #endif
    private var retryTask: Task<Void, Never>?
    private var danmakuRevision = 0
    #if os(iOS)
    private var outputObservation: NSKeyValueObservation?
    private var artwork: MPMediaItemArtwork?
    private var nowPlayingStamp = Date.distantPast
    #endif

    init(session: PlayerSession, app: AppModel) {
        self.app = app
        self.drama = session.drama
        self.episodeNumber = session.episodeNumber
        self.startPosition = session.startPosition
        self.localOnly = session.localOnly
        self.quality = app.settings.quality
        self.autoNext = app.settings.autoNext
        self.danmakuOn = app.settings.danmaku
        self.favorited = app.library.isFavorited(dramaID: session.drama.id) || app.cloudFavoriteIDs.contains(session.drama.id)
        player.preventsDisplaySleepDuringVideoPlayback = true
    }

    var currentEpisode: Episode? {
        episodes.first { $0.number == episodeNumber }
    }

    var title: String { drama.title }
    var episodeLabel: String { "第\(episodeNumber)集" }

    var currentSeason: SeasonEntry? {
        seasons.first { $0.drama.id == drama.id }
    }

    var nextSeason: SeasonEntry? {
        guard let current = currentSeason else { return nil }
        return seasons.first { $0.playable && $0.unit == current.unit && $0.number == current.number + 1 }
    }

    var upcomingSeason: SeasonEntry? {
        guard let current = currentSeason else { return nil }
        return seasons.first { $0.unit == current.unit && $0.number == current.number + 1 && !$0.playable }
    }

    var reservedUpcoming: Bool {
        guard let season = upcomingSeason else { return false }
        return app.reservations.isReserved(season.drama.sourceId)
    }

    var previousSeason: SeasonEntry? {
        guard let current = currentSeason else { return nil }
        return seasons.first { $0.playable && $0.unit == current.unit && $0.number == current.number - 1 }
    }

    var canGoNext: Bool {
        if episodeNumber < episodes.count { return true }
        if successorCountdown != nil || successorBusy { return false }
        if seasonsLoadedFor == drama.id { return nextSeason != nil }
        return drama.source == "hongguo"
    }

    var canGoPrevious: Bool {
        if episodeNumber > 1 { return true }
        if seasonsLoadedFor == drama.id { return previousSeason != nil }
        return drama.source == "hongguo"
    }

    var qualityLabel: String {
        switch quality {
        case 0: return "自动"
        case 1080: return "1080P"
        case 720: return "720P"
        case 480: return "480P"
        default: return quality >= 1080 ? "1080P" : "\(quality)P"
        }
    }

    var danmakuAvailable: Bool {
        guard let plan else { return false }
        return !plan.local && !plan.session.isEmpty && !plan.danmakuId.isEmpty
    }

    var danmakuSupported: Bool { danmakuOn && danmakuAvailable }

    func start() async {
        PlayerDiagnostics.log("start drama=\(drama.id) episode=\(episodeNumber) position=\(startPosition)")
        configureAudio()
        pictureBox.update(pictureAdjustments)
        configureObservers()
        #if os(iOS)
        configureRemoteCommands()
        #endif
        let favoriteSync = drama.source == "hongguo" && app.account.loggedIn
            ? Task { await app.ensureCloudFavorites() }
            : nil
        await loadEpisode(episodeNumber, position: startPosition)
        if let favoriteSync {
            _ = await favoriteSync.value
            guard !closed else { return }
            favorited = app.library.isFavorited(dramaID: drama.id) || app.cloudFavoriteIDs.contains(drama.id)
        }
    }

    private var inBackground: Bool {
        #if os(iOS)
        if backgrounded { return true }
        return UIApplication.shared.applicationState != .active
        #else
        return false
        #endif
    }

    var inBackgroundLog: Bool { inBackground }

    private func configureAudio(enteringBackground: Bool = false) {
        PlaybackAudio.activate(force: enteringBackground)
    }

    func handleScenePhase(_ phase: ScenePhase) {
        PlayerDiagnostics.log("scene \(String(describing: phase)) state=\(state) rate=\(player.rate)")
        switch phase {
        case .background:
            backgrounded = true
            resumeOnForeground = wantsPlayback || state == .playing || state == .buffering
            configureAudio(enteringBackground: true)
            if resumeOnForeground {
                wantsPlayback = true
                if player.rate == 0, state != .loading, state != .failed, state != .ended {
                    startPlayback()
                }
            }
        case .active:
            backgrounded = false
            configureAudio()
            if successorPending, state == .ended {
                successorPending = false
                beginSuccessorCountdown()
            }
            if resumeOnForeground, state != .failed, state != .ended, state != .loading, player.rate == 0 {
                startPlayback()
            }
            resumeOnForeground = false
            updateIdleTimer()
        default:
            break
        }
    }

    private func handleInterruption(typeRaw: UInt, optionsRaw: UInt) {
        #if os(iOS)
        guard let type = AVAudioSession.InterruptionType(rawValue: typeRaw) else { return }
        PlayerDiagnostics.log("audio interruption type=\(type.rawValue) state=\(state)")
        switch type {
        case .began:
            wasPlayingBeforeInterruption = wantsPlayback || state == .playing || state == .buffering
            wantsPlayback = false
            player.pause()
            if state != .failed, state != .ended { state = .paused }
        case .ended:
            let options = AVAudioSession.InterruptionOptions(rawValue: optionsRaw)
            configureAudio(enteringBackground: true)
            if wasPlayingBeforeInterruption, options.contains(.shouldResume) {
                startPlayback()
                state = .playing
            }
            wasPlayingBeforeInterruption = false
        @unknown default:
            break
        }
        #endif
    }

    private func configureObservers() {
        #if os(iOS)
        interruptionObserver = NotificationCenter.default.addObserver(
            forName: AVAudioSession.interruptionNotification,
            object: AVAudioSession.sharedInstance(),
            queue: .main
        ) { [weak self] note in
            let rawType = (note.userInfo?[AVAudioSessionInterruptionTypeKey] as? UInt) ?? 0
            let rawOptions = (note.userInfo?[AVAudioSessionInterruptionOptionKey] as? UInt) ?? 0
            MainActor.assumeIsolated {
                self?.handleInterruption(typeRaw: rawType, optionsRaw: rawOptions)
            }
        }
        routeObserver = NotificationCenter.default.addObserver(
            forName: AVAudioSession.routeChangeNotification,
            object: AVAudioSession.sharedInstance(),
            queue: .main
        ) { note in
            let reason = (note.userInfo?[AVAudioSessionRouteChangeReasonKey] as? UInt) ?? 0
            PlayerDiagnostics.log("audio route change reason=\(reason)")
        }
        #endif
        timeObserver = player.addPeriodicTimeObserver(
            forInterval: CMTime(seconds: 0.25, preferredTimescale: 600),
            queue: .main
        ) { [weak self] time in
            MainActor.assumeIsolated {
                self?.tick(time)
            }
        }
        endObserver = NotificationCenter.default.addObserver(
            forName: AVPlayerItem.didPlayToEndTimeNotification,
            object: nil,
            queue: .main
        ) { [weak self] note in
            guard let item = note.object as? AVPlayerItem else { return }
            MainActor.assumeIsolated {
                guard let self, item === self.player.currentItem else { return }
                self.handleEnded()
            }
        }
        failObserver = NotificationCenter.default.addObserver(
            forName: .AVPlayerItemFailedToPlayToEndTime,
            object: nil,
            queue: .main
        ) { [weak self] note in
            guard let item = note.object as? AVPlayerItem else { return }
            MainActor.assumeIsolated {
                guard let self, self.player.currentItem === item, self.state != .loading else { return }
                self.handlePlaybackFailure()
            }
        }
        statusObservation = player.observe(\.timeControlStatus, options: [.initial, .new]) { [weak self] player, _ in
            DispatchQueue.main.async {
                MainActor.assumeIsolated {
                    self?.updateControlState(player.timeControlStatus)
                }
            }
        }
        player.seek(to: .zero)
        #if os(iOS)
        player.volume = 1
        let audio = AVAudioSession.sharedInstance()
        volume = Double(audio.outputVolume)
        outputObservation = audio.observe(\.outputVolume, options: [.new]) { [weak self] _, _ in
            Task { @MainActor in
                guard let self, !self.closed else { return }
                self.volume = Double(AVAudioSession.sharedInstance().outputVolume)
            }
        }
        #else
        volume = min(max(app.settings.volume, 0), 1)
        player.volume = Float(volume)
        #endif
        player.audiovisualBackgroundPlaybackPolicy = .continuesIfPossible
    }

    // 播放期间常亮：空闲计时器跟随播放状态与播放意图；暂停、播完、关闭交还系统锁屏。
    private func updateIdleTimer() {
        #if os(iOS)
        UIApplication.shared.isIdleTimerDisabled = state == .playing || state == .buffering || wantsPlayback
        #endif
    }

    private func updateControlState(_ status: AVPlayer.TimeControlStatus) {
        guard !closed else { return }
        updateIdleTimer()
        switch status {
        case .playing:
            handoffDeadline = .distantPast
            handoffPending = false
            handoffTask?.cancel()
            handoffTask = nil
            #if os(iOS)
            handoffBackgroundHold?.end()
            handoffBackgroundHold = nil
            #endif
            loadWatchdog?.cancel()
            if state != .failed { state = .playing }
            updateNowPlaying(force: true)
        case .waitingToPlayAtSpecifiedRate:
            if state != .failed { state = .buffering }
        case .paused:
            guard let item = player.currentItem, item.status != .failed else { return }
            if wantsPlayback, inBackground, state == .buffering, Date() < handoffDeadline,
               player.rate == 0, item.currentTime().seconds < 0.5 {
                handoffDeadline = .distantPast
                player.playImmediately(atRate: Float(rate > 0 ? rate : 1))
                return
            }
            // 回前台切音频会话会让 AVPlayer 瞬间 .paused；还有播放意图就直接续播，
            // 不清意图，否则回 App 后播放器停在暂停等手动点播放。
            if wantsPlayback, !inBackground, player.rate == 0,
               state != .loading, state != .failed, state != .ended {
                player.play()
                return
            }
            if state == .playing, player.rate == 0 {
                resumeOnForeground = false
                wantsPlayback = false
            }
            if state != .failed && state != .ended && state != .loading && state != .buffering {
                state = .paused
            }
            updateNowPlaying(force: true)
        @unknown default:
            break
        }
    }

    func loadEpisode(_ number: Int, position: Double, autoplay: Bool = true, qualityOverride: Int? = nil) async {
        guard !closed else { return }
        generation += 1
        cancelSuccessorCountdown()
        loadWatchdog?.cancel()
        retryTask?.cancel()
        retryTask = nil
        itemStatusObservation?.invalidate()
        resetDanmaku()
        let current = generation
        loadTask?.cancel()
        let targetQuality = qualityOverride ?? quality
        let task = Task { [weak self] in
            guard let self else { return }
            await self.performLoad(number, position: position, autoplay: autoplay, quality: targetQuality, generation: current)
        }
        loadTask = task
        await task.value
    }

    private func performLoad(_ number: Int, position: Double, autoplay: Bool, quality requestedQuality: Int, generation current: Int) async {
        PlayerDiagnostics.log("load episode=\(number) quality=\(requestedQuality) autoplay=\(autoplay) background=\(inBackground)")
        guard !closed, generation == current, !Task.isCancelled else { return }
        let preserveItem = inBackground && autoplay
        #if os(iOS)
        let backgroundHold = preserveItem ? PlaybackAudio.hold("zhenhaokan.next") : nil
        defer { backgroundHold?.end() }
        #endif
        state = .loading
        controlsVisible = false
        error = nil
        self.position = position
        self.duration = 0
        if preserveItem {
            wantsPlayback = true
        } else {
            wantsPlayback = autoplay
            player.pause()
            player.replaceCurrentItem(with: nil)
        }
        preloadTask?.cancel()
        let previousSession = plan?.session ?? ""
        plan = nil
        await app.api.cancelPlayback()
        if !previousSession.isEmpty {
            await app.api.release(previousSession)
        }
        do {
            guard current == generation else { return }
            if detail == nil {
                let loaded = try await app.api.detail(drama)
                guard current == generation else { return }
                detail = loaded
            }
            guard let detail else { throw CoreFailure("剧集详情不可用") }
            episodes = detail.episodes
            guard !episodes.isEmpty else { throw CoreFailure("这部剧还没有可播放的剧集") }
            let numbers = episodes.map(\.number)
            let target = numbers.contains(number) ? number : (numbers.filter { $0 >= number }.min() ?? numbers.max() ?? number)
            guard let episode = episodes.first(where: { $0.number == target }) else {
                throw CoreFailure("没有找到第\(target)集")
            }
            episodeNumber = target
            if let cached = preloaded, cached.episode != target {
                preloaded = nil
                if !cached.plan.session.isEmpty {
                    await app.api.release(cached.plan.session)
                }
            }
            let resolved: PlaybackPlan
            var preparedItem: AVPlayerItem?
            if localOnly {
                guard let local = try await app.api.localPlayback(drama, episode: episode) else {
                    throw CoreFailure("本地视频不可用，请重新下载或选择在线播放")
                }
                resolved = local
            } else if let cached = preloaded,
                      cached.episode == target,
                      cached.quality == requestedQuality,
                      cached.item.status != .failed,
                      isUsablePreload(cached.plan) {
                preloaded = nil
                resolved = cached.plan
                preparedItem = cached.item
            } else {
                if let cached = preloaded {
                    preloaded = nil
                    if !cached.plan.session.isEmpty {
                        await app.api.release(cached.plan.session)
                    }
                }
                guard current == generation else { return }
                resolved = try await app.api.resolve(drama, episode: episode, quality: requestedQuality)
            }
            guard current == generation else {
                await app.api.release(resolved.session)
                return
            }
            plan = resolved
            fallbackAttempts = 0
            quality = requestedQuality
            qualities = resolved.qualities
            resetDanmaku()
            let item: AVPlayerItem
            if let preparedItem {
                item = preparedItem
            } else {
                let url = try await playableURL(for: resolved)
                guard current == generation else {
                    await app.api.release(resolved.session)
                    return
                }
                item = AVPlayerItem(url: url)
            }
            player.replaceCurrentItem(with: item)
            attachItem(item)
            player.rate = Float(rate)
            if position > 1 {
                await player.seek(to: CMTime(seconds: position, preferredTimescale: 600), toleranceBefore: .zero, toleranceAfter: .zero)
                guard current == generation else { return }
            }
            if autoplay {
                startPlayback()
                state = .buffering
            } else {
                wantsPlayback = false
                state = .paused
            }
            PlayerDiagnostics.log("load ok episode=\(target) session=\(resolved.session) url=\(resolved.url.prefix(48))")
            startLoadWatchdog()
            persist(force: true)
            schedulePreload(quality: requestedQuality)
            maybeLoadDanmaku()
            #if os(iOS)
            publishArtwork()
            #endif
            updateNowPlaying(force: true)
        } catch {
            guard current == generation else { return }
            PlayerDiagnostics.log("load failed episode=\(number) error=\(error.localizedDescription)")
            AppLog.player.debug("播放加载失败")
            wantsPlayback = false
            if preserveItem {
                player.pause()
            }
            await handleLoadFailure(error)
        }
    }

    private func isUsablePreload(_ plan: PlaybackPlan) -> Bool {
        guard !plan.url.isEmpty else { return false }
        guard plan.expiresAt > 0 else { return true }
        return Double(plan.expiresAt) / 1000 > Date().timeIntervalSince1970 + 5
    }

    private func schedulePreload(quality: Int) {
        preloadTask?.cancel()
        guard !localOnly, !closed else { return }
        guard let nextNumber = followingNumber,
              let nextEpisode = episodes.first(where: { $0.number == nextNumber }) else { return }
        let currentDrama = drama
        let currentEpisode = episodeNumber
        preloadTask = Task { [weak self] in
            guard let self else { return }
            try? await Task.sleep(for: .seconds(2))
            guard !Task.isCancelled, !self.closed, self.episodeNumber == currentEpisode else { return }
            guard let plan = try? await self.app.api.preload(currentDrama, episode: nextEpisode, quality: quality) else { return }
            guard !Task.isCancelled, !self.closed, self.episodeNumber == currentEpisode else {
                await self.app.api.release(plan.session)
                return
            }
            let url: URL
            do {
                url = try await self.mediaURL(for: plan)
            } catch {
                await self.app.api.release(plan.session)
                return
            }
            guard !Task.isCancelled, !self.closed, self.episodeNumber == currentEpisode else {
                await self.app.api.release(plan.session)
                return
            }
            if let old = self.preloaded, !old.plan.session.isEmpty {
                await self.app.api.release(old.plan.session)
            }
            guard !Task.isCancelled, !self.closed, self.episodeNumber == currentEpisode else {
                await self.app.api.release(plan.session)
                return
            }
            self.preloaded = PreparedEpisode(
                episode: nextNumber,
                quality: quality,
                plan: plan,
                item: AVPlayerItem(url: url)
            )
            PlayerDiagnostics.log("preload ready episode=\(nextNumber)")
        }
    }

    private func mediaURL(for plan: PlaybackPlan) async throws -> URL {
        if plan.decryptionKey.isEmpty {
            guard let url = plan.mediaURL else {
                throw CoreFailure("没有取到播放地址")
            }
            return url
        }
        return try await FFmpegDecoder.clearMedia(for: plan)
    }

    private func playableURL(for plan: PlaybackPlan) async throws -> URL {
        let encrypted = !plan.decryptionKey.isEmpty
        if encrypted {
            loadingMessage = "正在解密播放"
            state = .loading
        }
        defer {
            if encrypted { loadingMessage = "" }
        }
        return try await mediaURL(for: plan)
    }

    private func attachItem(_ item: AVPlayerItem) {
        item.videoComposition = videoPictureComposition(asset: item.asset, box: pictureBox)
        itemStatusObservation = item.observe(\.status, options: [.new]) { [weak self] item, _ in
            guard item.status == .failed else { return }
            let itemID = ObjectIdentifier(item)
            DispatchQueue.main.async {
                MainActor.assumeIsolated {
                    guard let self, let active = self.player.currentItem, ObjectIdentifier(active) == itemID else { return }
                    self.handlePlaybackFailure()
                }
            }
        }
    }

    private func startLoadWatchdog() {
        loadWatchdog?.cancel()
        let current = generation
        loadWatchdog = Task { [weak self] in
            var retries = 0
            var stalled = false
            while true {
                try? await Task.sleep(nanoseconds: stalled ? 15_000_000_000 : 25_000_000_000)
                guard !Task.isCancelled, let self else { return }
                guard self.generation == current, !self.closed, self.wantsPlayback else { return }
                if self.player.timeControlStatus == .playing {
                    stalled = false
                    continue
                }
                guard self.state == .buffering || self.state == .loading else { continue }
                guard self.player.currentItem?.status != .readyToPlay || self.duration == 0 else { continue }
                stalled = true
                if self.inBackground, retries < 6 {
                    retries += 1
                    PlayerDiagnostics.log("background stall retry=\(retries) episode=\(self.episodeNumber) state=\(self.state)")
                    self.player.playImmediately(atRate: Float(self.rate > 0 ? self.rate : 1))
                    continue
                }
                PlayerDiagnostics.log("load timeout episode=\(self.episodeNumber) background=\(self.inBackground) retries=\(retries)")
                self.wantsPlayback = false
                self.resumeOnForeground = false
                self.player.pause()
                self.error = "取流超时，请重试或切换片源"
                self.state = .failed
                self.controlsVisible = true
                self.updateNowPlaying(force: true)
                return
            }
        }
    }

    private func handleLoadFailure(_ error: Error) async {
        let current = generation
        if let plan, plan.hasAlternative {
            do {
                let next = try await app.api.fallback(plan)
                guard current == generation, !Task.isCancelled else { return }
                guard next.mediaURL != nil else {
                    throw CoreFailure("备用线路不可用")
                }
                self.plan = next
                let clearURL = try await playableURL(for: next)
                guard current == generation, !Task.isCancelled else { return }
                let item = AVPlayerItem(url: clearURL)
                player.replaceCurrentItem(with: item)
                attachItem(item)
                startPlayback()
                state = .buffering
                startLoadWatchdog()
                return
            } catch {
                // 继续走失败展示
            }
        }
        guard current == generation else { return }
        self.error = error.localizedDescription
        state = .failed
        controlsVisible = true
    }

    private func handlePlaybackFailure() {
        guard !closed else { return }
        guard retryTask == nil, state != .failed else { return }
        loadWatchdog?.cancel()
        let itemDetail = player.currentItem.map { item in
            "status=\(item.status.rawValue) err=\(item.error?.localizedDescription ?? "nil") dur=\(item.duration.seconds)"
        } ?? "noitem"
        PlayerDiagnostics.log("playback failure episode=\(episodeNumber) background=\(inBackground) wants=\(wantsPlayback) attempts=\(fallbackAttempts) item=\(itemDetail)")
        wantsPlayback = false
        player.pause()
        AppLog.player.debug("播放中断，尝试备用线路")
        if fallbackAttempts < 2 {
            fallbackAttempts += 1
            queueFallback()
            return
        }
        state = .failed
        error = "播放中断，请重试或切换片源"
    }

    private static func safePrefix(_ url: String) -> String {
        if url.hasPrefix("/") { return "file:" + url.suffix(24) }
        guard let value = URL(string: url) else { return "invalid" }
        return "\(value.scheme ?? "?")://\(value.host ?? "?"):\(value.port ?? 0)\(value.path.prefix(24))"
    }

    private func queueFallback() {
        guard retryTask == nil, !closed else { return }
        let current = generation
        retryTask = Task { [weak self] in
            guard let self, current == self.generation, !Task.isCancelled else { return }
            defer { if current == self.generation { self.retryTask = nil } }
            await self.retryWithFallback()
        }
    }

    private func retryWithFallback() async {
        let current = generation
        guard let plan else { return }
        do {
            let next = try await app.api.fallback(plan)
            guard current == generation, !Task.isCancelled else { return }
            guard next.mediaURL != nil else {
                throw CoreFailure("备用线路不可用")
            }
            self.plan = next
            let position = self.position
            let clearURL = try await playableURL(for: next)
            guard current == generation, !Task.isCancelled else { return }
            let item = AVPlayerItem(url: clearURL)
            player.replaceCurrentItem(with: item)
            attachItem(item)
            error = nil
            startPlayback()
            if position > 1 {
                await player.seek(to: CMTime(seconds: position, preferredTimescale: 600))
            }
            guard current == generation else { return }
            state = player.timeControlStatus == .playing ? .playing : .buffering
            startLoadWatchdog()
        } catch {
            guard current == generation, !Task.isCancelled else { return }
            state = .failed
            self.error = "播放中断，请重试或切换片源"
        }
    }

    func retry() {
        if let plan, plan.hasAlternative {
            queueFallback()
        } else {
            Task {
                await loadEpisode(episodeNumber, position: position)
            }
        }
    }

    private func tick(_ time: CMTime) {
        guard !closed else { return }
        let seconds = time.seconds
        if seconds.isFinite, seconds >= 0 {
            position = seconds
        }
        if let itemDuration = player.currentItem?.duration.seconds, itemDuration.isFinite, itemDuration > 0 {
            duration = itemDuration
        }
        if duration > 0 {
            maybeLoadDanmaku()
        }
        updateNowPlaying()
        if Date().timeIntervalSince(lastPersist) > 8 {
            persist()
        }
        if app.account.loggedIn, Date().timeIntervalSince(lastCloudReport) > 30 {
            lastCloudReport = Date()
            reportProgress()
        }
    }

    private func handleEnded() {
        guard !closed, state != .loading, state != .ended else { return }
        PlayerDiagnostics.log("ended episode=\(episodeNumber) background=\(inBackground) wants=\(wantsPlayback) state=\(state)")
        persist(force: true)
        reportProgress()
        if autoNext, let nextNumber = followingNumber {
            handoffGeneration += 1
            handoffPending = inBackground
            if let prepared = takePrepared(episode: nextNumber) {
                playPrepared(prepared)
            } else {
                Task {
                    await loadEpisode(nextNumber, position: 0)
                }
            }
            return
        }
        if autoNext {
            handoffGeneration += 1
            handoffPending = inBackground
            Task { await continueAcrossSeason() }
            return
        }
        handoffPending = false
        handoffDeadline = .distantPast
        wantsPlayback = false
        state = .ended
        controlsVisible = true
        if drama.source == "hongguo" {
            Task { await loadSeasonsIfNeeded() }
        }
    }

    private func continueAcrossSeason(manual: Bool = false) async {
        await loadSeasonsIfNeeded()
        guard !closed, let season = nextSeason, manual || autoNext else {
            if !manual, !closed {
                if autoNext {
                    beginSuccessorCountdown()
                } else {
                    wantsPlayback = false
                    state = .ended
                    controlsVisible = true
                }
            }
            return
        }
        await switchToSeason(season, episode: 1)
    }

    func cancelSuccessorCountdown() {
        countdownTask?.cancel()
        countdownTask = nil
        successorCountdown = nil
        successorPending = false
    }

    private func beginSuccessorCountdown() {
        guard !closed else { return }
        cancelSuccessorCountdown()
        wantsPlayback = false
        state = .ended
        controlsVisible = true
        if inBackground {
            successorPending = true
            return
        }
        successorCountdown = 3
        countdownTask = Task { @MainActor in
            for remaining in stride(from: 3, through: 1, by: -1) {
                try? await Task.sleep(for: .seconds(1))
                guard !Task.isCancelled, !closed, successorCountdown == remaining else { return }
                successorCountdown = remaining - 1
            }
            guard !Task.isCancelled, !closed else { return }
            successorCountdown = nil
            playRandomSuccessor()
        }
    }

    func playRandomSuccessor() {
        guard !closed, !successorBusy else { return }
        cancelSuccessorCountdown()
        successorBusy = true
        Task {
            defer { successorBusy = false }
            var excluded = Set(app.library.history.map(\.drama.id))
            excluded.insert(drama.id)
            var pool: [Drama] = []
            if drama.source == "hongguo" {
                if let page = try? await app.api.recommendations(genre: "recommend") {
                    pool = page.items
                }
            } else if let cached = app.cachedHuangguo[drama.source] {
                pool = cached
            } else if let page = try? await app.api.catalog(source: drama.source) {
                pool = page.items
            }
            pool = pool.filter { !$0.id.isEmpty && !excluded.contains($0.id) }
            guard !closed else { return }
            guard let pick = pool.randomElement() else {
                wantsPlayback = false
                state = .ended
                controlsVisible = true
                return
            }
            app.toast.show("换一部《\(pick.title)》", style: .info)
            drama = pick
            detail = nil
            episodes = []
            seasons = []
            seasonsLoadedFor = ""
            seasonsFetchID = ""
            favorited = app.library.isFavorited(dramaID: pick.id) || app.cloudFavoriteIDs.contains(pick.id)
            await loadEpisode(1, position: 0)
        }
    }

    private func retreatAcrossSeason() async {
        await loadSeasonsIfNeeded()
        guard !closed, let season = previousSeason else { return }
        await switchToSeason(season, episode: .max)
    }

    private func takePrepared(episode number: Int) -> PreparedEpisode? {
        guard let prepared = preloaded,
              prepared.episode == number,
              prepared.quality == quality,
              prepared.item.status != .failed,
              isUsablePreload(prepared.plan) else { return nil }
        preloaded = nil
        return prepared
    }

    private func playPrepared(_ prepared: PreparedEpisode) {
        guard !closed else { return }
        #if os(iOS)
        handoffBackgroundHold?.end()
        handoffBackgroundHold = inBackground ? PlaybackAudio.hold("zhenhaokan.prepared-handoff") : nil
        #endif
        let completedHandoff = handoffGeneration
        generation += 1
        loadTask?.cancel()
        let previousSession = plan?.session ?? ""
        retryTask?.cancel()
        retryTask = nil
        episodeNumber = prepared.episode
        plan = prepared.plan
        fallbackAttempts = 0
        quality = prepared.quality
        qualities = prepared.plan.qualities
        error = nil
        resetDanmaku()
        position = 0
        duration = 0
        player.replaceCurrentItem(with: prepared.item)
        attachItem(prepared.item)
        state = .buffering
        if handoffPending && inBackground {
            handoffDeadline = Date().addingTimeInterval(6)
        }
        startPlayback()
        controlsVisible = false
        PlayerDiagnostics.log("advance episode=\(prepared.episode) background=\(inBackground) handoff=\(completedHandoff)")
        handoffTask?.cancel()
        if handoffPending && inBackground {
            handoffDeadline = Date().addingTimeInterval(6)
            handoffTask = Task { [weak self] in
                try? await Task.sleep(for: .seconds(8))
                guard let self, !Task.isCancelled else { return }
                self.handoffPending = false
                self.handoffDeadline = .distantPast
                #if os(iOS)
                self.handoffBackgroundHold?.end()
                self.handoffBackgroundHold = nil
                #endif
                self.handoffTask = nil
            }
        } else {
            handoffPending = false
            handoffDeadline = .distantPast
        }
        startLoadWatchdog()
        persist(force: true)
        schedulePreload(quality: prepared.quality)
        maybeLoadDanmaku()
        updateNowPlaying(force: true)
        let session = previousSession
        Task {
            if !session.isEmpty {
                await app.api.release(session)
            }
        }
    }

    private func startPlayback() {
        guard !closed else { return }
        wantsPlayback = true
        handoffDeadline = handoffPending && inBackground ? Date().addingTimeInterval(4) : .distantPast
        handoffPending = false
        let speed = Float(rate > 0 ? rate : 1)
        PlayerDiagnostics.log("startPlayback episode=\(episodeNumber) background=\(inBackground) speed=\(speed)")
        if inBackground {
            player.playImmediately(atRate: speed)
        } else {
            player.play()
            if abs(rate - 1) > 0.01 {
                player.rate = speed
            }
        }
        updateIdleTimer()
    }

    func persist(force: Bool = false) {
        guard drama.id.isEmpty == false, episodeNumber > 0 else { return }
        if !force && Date().timeIntervalSince(lastPersist) < 3 { return }
        lastPersist = Date()
        app.library.record(
            drama: drama,
            episode: episodeNumber,
            position: position,
            duration: duration
        )
        app.touchLibrary()
    }

    func reportProgress() {
        guard app.account.loggedIn, drama.source == "hongguo" else { return }
        let current = (drama, episodeNumber, position, duration, Date())
        Task {
            await app.api.reportProgress(current.0, episode: current.1, position: current.2, duration: current.3, updatedAt: current.4)
        }
    }

    func togglePlayPause() {
        switch state {
        case .playing, .buffering:
            wantsPlayback = false
            resumeOnForeground = false
            handoffDeadline = .distantPast
            player.pause()
            state = .paused
            persist(force: true)
        case .ended:
            Task { await loadEpisode(episodeNumber, position: 0) }
        default:
            startPlayback()
            state = .playing
        }
        updateIdleTimer()
        controlsVisible = true
        updateNowPlaying(force: true)
    }

    func playIfPaused() {
        guard state == .paused || state == .ended else { return }
        startPlayback()
        state = .playing
    }

    func updateNowPlaying(force: Bool = false) {
        #if os(iOS)
        guard !closed else { return }
        if !force, Date().timeIntervalSince(nowPlayingStamp) < 1 { return }
        nowPlayingStamp = Date()
        var info: [String: Any] = [
            MPMediaItemPropertyTitle: title,
            MPMediaItemPropertyArtist: "\(episodeLabel) · \(qualityLabel)",
            MPNowPlayingInfoPropertyElapsedPlaybackTime: position,
            MPNowPlayingInfoPropertyPlaybackRate: state == .playing ? rate : 0,
            MPNowPlayingInfoPropertyMediaType: MPNowPlayingInfoMediaType.video.rawValue,
        ]
        if duration > 0 {
            info[MPMediaItemPropertyPlaybackDuration] = duration
        }
        if let artwork {
            info[MPMediaItemPropertyArtwork] = artwork
        }
        let center = MPNowPlayingInfoCenter.default()
        center.nowPlayingInfo = info
        center.playbackState = state == .playing || state == .buffering ? .playing : .paused
        #else
        _ = force
        #endif
    }

    #if os(iOS)
    private struct ArtworkBox: @unchecked Sendable {
        let image: UIImage
    }

    private func publishArtwork() {
        guard artwork == nil else { return }
        let target = drama
        Task { [weak self] in
            guard let info = try? await self?.app.api.cover(target), !info.path.isEmpty,
                  let image = UIImage(contentsOfFile: info.path) else { return }
            guard let self else { return }
            self.artwork = Self.artwork(box: ArtworkBox(image: image))
            self.updateNowPlaying(force: true)
        }
    }

    nonisolated private static func artwork(box: ArtworkBox) -> MPMediaItemArtwork {
        MPMediaItemArtwork(boundsSize: box.image.size) { @Sendable _ in box.image }
    }

    private func configureRemoteCommands() {
        let center = MPRemoteCommandCenter.shared()
        center.playCommand.removeTarget(nil)
        center.pauseCommand.removeTarget(nil)
        center.togglePlayPauseCommand.removeTarget(nil)
        center.nextTrackCommand.removeTarget(nil)
        center.previousTrackCommand.removeTarget(nil)
        center.changePlaybackPositionCommand.removeTarget(nil)
        center.playCommand.addTarget { @Sendable [weak self] _ in
            Task { @MainActor in self?.resumeFromControl() }
            return .success
        }
        center.pauseCommand.addTarget { @Sendable [weak self] _ in
            Task { @MainActor in self?.pauseFromControl() }
            return .success
        }
        center.togglePlayPauseCommand.addTarget { @Sendable [weak self] _ in
            Task { @MainActor in self?.togglePlayPause() }
            return .success
        }
        center.nextTrackCommand.isEnabled = true
        center.nextTrackCommand.addTarget { @Sendable [weak self] _ in
            Task { @MainActor in self?.next() }
            return .success
        }
        center.previousTrackCommand.isEnabled = true
        center.previousTrackCommand.addTarget { @Sendable [weak self] _ in
            Task { @MainActor in self?.previous() }
            return .success
        }
        center.changePlaybackPositionCommand.isEnabled = true
        center.changePlaybackPositionCommand.addTarget { @Sendable [weak self] event in
            guard let event = event as? MPChangePlaybackPositionCommandEvent else { return .commandFailed }
            let target = event.positionTime
            Task { @MainActor in self?.seek(to: target) }
            return .success
        }
    }

    private func resumeFromControl() {
        guard !closed else { return }
        PlayerDiagnostics.log("remote play state=\(state) background=\(inBackground)")
        if state == .ended {
            Task { await loadEpisode(episodeNumber, position: 0) }
            return
        }
        handoffDeadline = .distantPast
        handoffPending = false
        startPlayback()
        state = .playing
        updateNowPlaying(force: true)
    }

    private func pauseFromControl() {
        guard state == .playing || state == .buffering else { return }
        PlayerDiagnostics.log("remote pause background=\(inBackground)")
        wantsPlayback = false
        resumeOnForeground = false
        handoffDeadline = .distantPast
        player.pause()
        state = .paused
        persist(force: true)
        updateNowPlaying(force: true)
    }

    private func clearNowPlaying() {
        artwork = nil
        MPNowPlayingInfoCenter.default().nowPlayingInfo = nil
    }
    #endif

    func seek(to seconds: Double) {
        let target = min(max(seconds, 0), duration > 0 ? duration : seconds)
        player.seek(to: CMTime(seconds: target, preferredTimescale: 600), toleranceBefore: .zero, toleranceAfter: .zero)
        position = target
        cancelDanmaku()
        danmakuItems.removeAll()
        danmakuLastLoad = .distantPast
        maybeLoadDanmaku()
        updateNowPlaying(force: true)
    }

    func skip(_ delta: Double) {
        seek(to: position + delta)
        controlsVisible = true
    }

    func setRate(_ value: Double) {
        rate = value
        if state == .playing || state == .buffering {
            player.rate = Float(value)
        }
    }

    var longPressSpeedActive: Bool { longPressSpeedBackup != nil }

    func beginLongPressSpeed() {
        guard longPressSpeedBackup == nil, seekDragStart == nil else { return }
        longPressSpeedBackup = rate
        setRate(3)
    }

    func endLongPressSpeed() {
        guard let backup = longPressSpeedBackup else { return }
        longPressSpeedBackup = nil
        setRate(backup)
    }

    private var holdSpeedTask: Task<Void, Never>?
    private var holdSpeedExhausted = false

    func holdSpeedPressBegan() {
        guard !holdSpeedExhausted, !longPressSpeedActive, holdSpeedTask == nil else { return }
        holdSpeedTask = Task { [weak self] in
            try? await Task.sleep(nanoseconds: 400_000_000)
            guard !Task.isCancelled, let self else { return }
            self.holdSpeedTask = nil
            self.beginLongPressSpeed()
        }
    }

    func holdSpeedPressMoved(_ translation: CGSize) {
        guard !holdSpeedExhausted, hypot(translation.width, translation.height) > 48 else { return }
        holdSpeedExhausted = true
        holdSpeedTask?.cancel()
        holdSpeedTask = nil
        endLongPressSpeed()
    }

    func holdSpeedPressEnded() {
        holdSpeedExhausted = false
        holdSpeedTask?.cancel()
        holdSpeedTask = nil
        endLongPressSpeed()
    }

    func setQuality(_ value: Int) {
        guard value != quality else { return }
        let paused = !wantsPlayback && state != .playing
        let target = position
        Task {
            await loadEpisode(episodeNumber, position: target, autoplay: !paused, qualityOverride: value)
        }
    }

    func setAspect(_ value: VideoAspect) {
        aspect = value
    }

    var volumeDragActive: Bool { volumeDragStart != nil }

    func volumeDragMoved(_ translationY: CGFloat, height: CGFloat) {
        if volumeDragStart == nil {
            volumeDragHeight = max(height, 1)
            #if os(iOS)
            volumeDragStart = Double(AVAudioSession.sharedInstance().outputVolume)
            #else
            volumeDragStart = volume
            #endif
            volumeHudVisible = true
        }
        guard let start = volumeDragStart else { return }
        applyVolume(start - Double(translationY) / Double(volumeDragHeight) * 1.25)
    }

    func volumeDragEnded() {
        volumeDragStart = nil
        app.settings.volume = volume
        scheduleVolumeHudHide()
    }

    var seekDragActive: Bool { seekDragStart != nil }

    var seekDragDelta: Double {
        guard seekDragStart != nil else { return 0 }
        return seekHudPosition - seekDragOrigin
    }

    func seekDragMoved(_ translationX: CGFloat, width: CGFloat) {
        guard duration > 0 else { return }
        if seekDragStart == nil {
            seekDragWidth = max(width, 1)
            let origin = min(max(position, 0), duration)
            seekDragStart = origin
            seekDragOrigin = origin
            seekHudPosition = origin
            seekHudVisible = true
        }
        guard let start = seekDragStart else { return }
        seekHudPosition = min(max(start + Double(translationX) / Double(seekDragWidth) * duration, 0), duration)
    }

    func seekDragEnded() {
        guard seekDragStart != nil else { return }
        seekDragStart = nil
        let target = seekHudPosition
        seekHudVisible = false
        seek(to: target)
    }

    func applyVolume(_ value: Double) {
        volume = min(max(value, 0), 1)
        #if os(iOS)
        player.volume = 1
        systemVolume.set(volume)
        #else
        player.volume = Float(volume)
        #endif
        volumeHudVisible = true
        scheduleVolumeHudHide()
    }

    private func scheduleVolumeHudHide() {
        volumeHudTask?.cancel()
        volumeHudTask = Task { [weak self] in
            try? await Task.sleep(nanoseconds: 1_200_000_000)
            guard !Task.isCancelled, let self else { return }
            self.volumeHudVisible = false
        }
    }

    var pictureBrightness: Double {
        get { app.settings.pictureBrightness }
        set { app.settings.pictureBrightness = min(max(newValue, 0), 1) }
    }

    var pictureSaturation: Double {
        get { app.settings.pictureSaturation }
        set { app.settings.pictureSaturation = min(max(newValue, 0), 1) }
    }

    var pictureContrast: Double {
        get { app.settings.pictureContrast }
        set { app.settings.pictureContrast = min(max(newValue, 0), 1) }
    }

    var pictureSharpness: Double {
        get { app.settings.pictureSharpness }
        set { app.settings.pictureSharpness = min(max(newValue, 0), 1) }
    }

    var pictureHue: Double {
        get { app.settings.pictureHue }
        set { app.settings.pictureHue = min(max(newValue, 0), 1) }
    }

    var pictureTemperature: Double {
        get { app.settings.pictureTemperature }
        set { app.settings.pictureTemperature = min(max(newValue, 0), 1) }
    }

    var pictureVignette: Double {
        get { app.settings.pictureVignette }
        set { app.settings.pictureVignette = min(max(newValue, 0), 1) }
    }

    var pictureAdjustments: PictureAdjustments {
        PictureAdjustments(
            brightness: app.settings.pictureBrightness,
            saturation: app.settings.pictureSaturation,
            contrast: app.settings.pictureContrast,
            sharpness: app.settings.pictureSharpness,
            hue: app.settings.pictureHue,
            temperature: app.settings.pictureTemperature,
            vignette: app.settings.pictureVignette
        )
    }

    func commitPictureAdjustments(_ adjustments: PictureAdjustments) {
        app.settings.pictureBrightness = adjustments.brightness
        app.settings.pictureSaturation = adjustments.saturation
        app.settings.pictureContrast = adjustments.contrast
        app.settings.pictureSharpness = adjustments.sharpness
        app.settings.pictureHue = adjustments.hue
        app.settings.pictureTemperature = adjustments.temperature
        app.settings.pictureVignette = adjustments.vignette
        pictureBox.update(adjustments)
    }

    // 拖动期间实时预览：只改逐帧滤镜的当前值，不落盘、不重建 composition。
    func previewPictureAdjustments(_ adjustments: PictureAdjustments) {
        pictureBox.update(adjustments)
    }

    func endPicturePreview() {
        pictureBox.update(pictureAdjustments)
    }

    private var followingNumber: Int? {
        episodes.map(\.number).filter { $0 > episodeNumber }.min()
    }

    private var precedingNumber: Int? {
        episodes.map(\.number).filter { $0 < episodeNumber }.max()
    }

    func next() {
        guard canGoNext else { return }
        if let number = followingNumber {
            Task { await loadEpisode(number, position: 0) }
            return
        }
        Task { await continueAcrossSeason(manual: true) }
    }

    func previous() {
        guard canGoPrevious else { return }
        if let number = precedingNumber {
            Task { await loadEpisode(number, position: 0) }
            return
        }
        Task { await retreatAcrossSeason() }
    }

    func openSeason(_ entry: SeasonEntry, episode number: Int) {
        guard entry.playable, entry.drama.id != drama.id else { return }
        showEpisodes = false
        Task { await switchToSeason(entry, episode: number) }
    }

    func loadSeasonsIfNeeded() async {
        let id = drama.id
        guard drama.source == "hongguo", !id.isEmpty, !closed else { return }
        if seasons.contains(where: { $0.drama.id == id }) || seasonsLoadedFor == id || seasonsFetchID == id {
            return
        }
        seasonsFetchID = id
        while state == .loading || state == .buffering {
            try? await Task.sleep(nanoseconds: 200_000_000)
            if Task.isCancelled || closed || drama.id != id {
                if seasonsFetchID == id { seasonsFetchID = "" }
                return
            }
        }
        if closed || drama.id != id {
            if seasonsFetchID == id { seasonsFetchID = "" }
            return
        }
        let requested = drama
        let items = (try? await app.api.seasons(requested)) ?? []
        guard !closed, drama.id == id else { return }
        seasonsFetchID = ""
        guard items.contains(where: { $0.drama.id == id }) else { return }
        seasonsLoadedFor = id
        seasons = items.sorted { $0.number < $1.number }
    }

    private func switchToSeason(_ entry: SeasonEntry, episode number: Int) async {
        guard entry.playable, entry.drama.id != drama.id else { return }
        showEpisodes = false
        preloadTask?.cancel()
        if let old = preloaded, !old.plan.session.isEmpty {
            let session = old.plan.session
            preloaded = nil
            await app.api.release(session)
        } else {
            preloaded = nil
        }
        detail = nil
        episodes = []
        drama = entry.drama
        favorited = app.library.isFavorited(dramaID: entry.drama.id) || app.cloudFavoriteIDs.contains(entry.drama.id)
        if seasons.contains(where: { $0.drama.id == entry.drama.id }) {
            seasonsLoadedFor = entry.drama.id
        }
        await loadEpisode(number, position: 0)
    }

    func selectEpisode(_ number: Int) {
        showEpisodes = false
        guard number != episodeNumber else { return }
        Task { await loadEpisode(number, position: 0) }
    }

    func switchSource(to group: SourceGroup) async {
        showSources = false
        app.busy = "正在切换到\(group.title)"
        defer { app.busy = nil }
        do {
            let match = try await SourceSwitcher.find(drama, in: group, app: app)
            let resume = position
            let number = episodeNumber
            preloadTask?.cancel()
            if let old = preloaded, !old.plan.session.isEmpty {
                await app.api.release(old.plan.session)
            }
            preloaded = nil
            drama = match
            detail = nil
            episodes = []
            seasons = []
            seasonsLoadedFor = ""
            seasonsFetchID = ""
            favorited = app.library.isFavorited(dramaID: match.id) || app.cloudFavoriteIDs.contains(match.id)
            app.toast.show("已切换到\(group.title)", style: .success)
            await loadEpisode(number, position: resume)
        } catch {
            app.toast.show(error.localizedDescription, style: .error)
        }
    }

    func toggleReserve() {
        guard let season = upcomingSeason, !reserveBusy else { return }
        guard app.requireLogin() else { return }
        let removing = app.reservations.isReserved(season.drama.sourceId)
        reserveBusy = true
        Task {
            defer { reserveBusy = false }
            do {
                try await app.api.hongguoCommand(
                    kind: "reservations",
                    command: removing ? "remove" : "add",
                    drama: season.drama
                )
                if removing { app.reservations.markUnreserved(season.drama.sourceId) }
                else { app.reservations.markReserved(season.drama.sourceId) }
                app.toast.show(
                    removing ? "已取消预约" : "已预约，\(season.drama.title)\(season.label)上线后提醒你",
                    style: .success
                )
                await app.reservations.check(app: app, force: true)
            } catch {
                app.toast.show(error.localizedDescription, style: .error)
            }
        }
    }

    func toggleFavorite() async {
        guard !favoriteBusy else { return }
        guard drama.source == "hongguo" else {
            let added = app.library.toggleFavorite(drama)
            favorited = added
            app.touchLibrary()
            app.toast.show(added ? "已收藏" : "已取消", style: .success)
            return
        }
        guard app.requireLogin() else { return }
        let adding = !favorited
        favoriteBusy = true
        defer { favoriteBusy = false }
        do {
            try await app.api.hongguoCommand(kind: "favorites", command: adding ? "add" : "remove", drama: drama)
            favorited = adding
            if adding { app.cloudFavoriteIDs.insert(drama.id) } else { app.cloudFavoriteIDs.remove(drama.id) }
            app.toast.show(adding ? "已收藏" : "已取消", style: .success)
            Task { await app.syncChaseShelf() }
        } catch {
            app.toast.show(error.localizedDescription, style: .error)
        }
    }

    func toggleDanmaku() {
        if plan != nil, !danmakuAvailable {
            app.toast.show(drama.source == "hongguo" ? "本集暂时取不到弹幕" : "当前片源没有弹幕，红果才有", style: .info)
            return
        }
        danmakuOn.toggle()
        app.settings.danmaku = danmakuOn
        if danmakuOn {
            danmakuLastLoad = .distantPast
            danmakuFailureReported = false
            maybeLoadDanmaku()
        } else {
            cancelDanmaku()
            danmakuItems.removeAll()
        }
    }

    func downloadCurrent() {
        guard let detail, let episode = currentEpisode else { return }
        Task {
            do {
                let added = try await app.api.enqueueDownloads(detail, episodes: [episode])
                app.toast.show(added > 0 ? "已加入下载" : "已在下载列表", style: .success)
            } catch {
                app.toast.show(error.localizedDescription, style: .error)
            }
        }
    }

    func saveProgressNow() {
        persist(force: true)
        reportProgress()
    }

    func close() {
        if isFullscreen {
            isFullscreen = false
            #if os(iOS)
            OrientationController.portrait()
            #endif
        }
        guard !closed else { return }
        closed = true
        cancelSuccessorCountdown()
        #if os(iOS)
        UIApplication.shared.isIdleTimerDisabled = false
        #endif
        generation += 1
        retryTask?.cancel()
        retryTask = nil
        handoffTask?.cancel()
        handoffTask = nil
        #if os(iOS)
        handoffBackgroundHold?.end()
        handoffBackgroundHold = nil
        outputObservation?.invalidate()
        clearNowPlaying()
        #endif
        wantsPlayback = false
        saveProgressNow()
        player.pause()
        player.replaceCurrentItem(with: nil)
        if let timeObserver {
            player.removeTimeObserver(timeObserver)
            self.timeObserver = nil
        }
        if let endObserver {
            NotificationCenter.default.removeObserver(endObserver)
            self.endObserver = nil
        }
        if let failObserver {
            NotificationCenter.default.removeObserver(failObserver)
            self.failObserver = nil
        }
        statusObservation?.invalidate()
        statusObservation = nil
        loadTask?.cancel()
        loadWatchdog?.cancel()
        itemStatusObservation?.invalidate()
        itemStatusObservation = nil
        danmakuTask?.cancel()
        PlayerDiagnostics.log("close episode=\(episodeNumber) state=\(state)")
        if let interruptionObserver {
            NotificationCenter.default.removeObserver(interruptionObserver)
            self.interruptionObserver = nil
        }
        if let routeObserver {
            NotificationCenter.default.removeObserver(routeObserver)
            self.routeObserver = nil
        }
        preloadTask?.cancel()
        preloadTask = nil
        let preloadedSession = preloaded?.plan.session ?? ""
        preloaded = nil
        let session = plan?.session ?? ""
        plan = nil
        Task {
            if !session.isEmpty { await app.api.release(session) }
            if !preloadedSession.isEmpty { await app.api.release(preloadedSession) }
            await app.api.cancelPlayback()
        }
        #if os(iOS)
        PlaybackAudio.deactivate()
        #endif
    }

    private func cancelDanmaku() {
        danmakuRevision += 1
        danmakuTask?.cancel()
        danmakuTask = nil
    }

    private func resetDanmaku() {
        cancelDanmaku()
        danmakuPages.removeAll()
        danmakuItems.removeAll()
        danmakuLastLoad = .distantPast
        danmakuFailureReported = false
    }

    private var danmakuLogTick = 0

    private func maybeLoadDanmaku() {
        guard danmakuOn, let plan, !plan.local, !plan.danmakuId.isEmpty else { return }
        guard !closed, duration > position, position >= 0, danmakuTask == nil else { return }
        let start = Int(position * 1000) / 30000 * 30000
        if let cached = danmakuPages[start] {
            if danmakuItems.isEmpty { danmakuItems = cached.items }
            return
        }
        guard Date().timeIntervalSince(danmakuLastLoad) >= 2 else { return }
        let revision = danmakuRevision
        danmakuTask = Task { [weak self] in
            guard let self, revision == self.danmakuRevision else { return }
            defer { if revision == self.danmakuRevision { self.danmakuTask = nil } }
            await self.loadDanmakuWindow(start: start)
        }
    }

    // 一集只弹一次弹幕失败：失败后每 2 秒静默重试，重试成功不再打扰用户。
    private func reportDanmakuFailure(_ error: Error) {
        guard danmakuOn, !closed else { return }
        if danmakuItems.isEmpty, let plan, !plan.danmakuId.isEmpty, !danmakuFailureReported {
            danmakuFailureReported = true
            app.toast.show("弹幕加载失败：\(error.localizedDescription)", style: .error)
        }
    }

    private func loadDanmakuWindow(start window: Int) async {
        guard !closed, danmakuOn, let plan, !plan.local, !plan.danmakuId.isEmpty,
              duration > position, Int(duration * 1000) > window else { return }
        danmakuLastLoad = Date()
        let durationMs = max(Int(duration * 1000), window + 1)
        do {
            let page = try await app.api.danmaku(plan: plan, startMs: window, durationMs: durationMs)
            guard !closed, !Task.isCancelled, danmakuOn, plan.session == self.plan?.session else { return }
            danmakuFailureReported = false
            danmakuPages[window] = page
            PlayerDiagnostics.log("danmaku loaded window=\(window) items=\(page.items.count) nextMs=\(page.nextMs) position=\(Int(position))")
            let cutoff = position * 1000 - 12_000
            danmakuItems.removeAll { Double($0.timeMs) < cutoff }
            danmakuItems.append(contentsOf: page.items)
            danmakuItems.sort { $0.timeMs < $1.timeMs }
            if danmakuPages.count > 6 {
                let keys = danmakuPages.keys.sorted()
                for key in keys.dropLast(6) { danmakuPages.removeValue(forKey: key) }
            }
        } catch {
            guard !Task.isCancelled, plan.session == self.plan?.session else { return }
            let message = error.localizedDescription.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
            if error is CancellationError || (error as? URLError)?.code == .cancelled ||
                message == "context canceled" || message.hasSuffix(": context canceled") {
                return
            }
            PlayerDiagnostics.log("danmaku failed \(error.localizedDescription)")
            reportDanmakuFailure(error)
        }
    }
}

@MainActor
final class PlaybackBackgroundHold {
    #if os(iOS)
    private var id: UIBackgroundTaskIdentifier = .invalid
    #endif

    init(name: String) {
        #if os(iOS)
        id = UIApplication.shared.beginBackgroundTask(withName: name) { [weak self] in
            MainActor.assumeIsolated {
                self?.end()
            }
        }
        #else
        _ = name
        #endif
    }

    func end() {
        #if os(iOS)
        let current = id
        guard current != .invalid else { return }
        id = .invalid
        UIApplication.shared.endBackgroundTask(current)
        #endif
    }
}

@MainActor
enum PlaybackAudio {
    #if os(iOS)
    private static var categoryReady = false
    private static var activated = false
    #endif

    static func hold(_ name: String) -> PlaybackBackgroundHold {
        PlaybackBackgroundHold(name: name)
    }

    static func activate(force: Bool) {
        #if os(iOS)
        let session = AVAudioSession.sharedInstance()
        do {
            if !categoryReady {
                try session.setCategory(.playback, mode: .moviePlayback)
                categoryReady = true
                PlayerDiagnostics.log("audio category=playback")
            }
            if force || !activated {
                try session.setActive(true)
                activated = true
                PlayerDiagnostics.log("audio active force=\(force)")
            }
        } catch {
            PlayerDiagnostics.log("audio configure failed: \(error.localizedDescription)")
            AppLog.player.error("音频会话配置失败: \(error.localizedDescription, privacy: .public)")
        }
        #endif
    }

    static func deactivate() {
        #if os(iOS)
        try? AVAudioSession.sharedInstance().setActive(false, options: .notifyOthersOnDeactivation)
        activated = false
        #endif
    }
}
