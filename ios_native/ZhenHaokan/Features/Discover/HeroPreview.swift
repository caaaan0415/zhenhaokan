import AVFoundation
import SwiftUI

struct HeroPreview: View {
    let drama: Drama
    let active: Bool
    @Environment(AppModel.self) private var app
    @Environment(\.scenePhase) private var scenePhase

    @State private var player = AVPlayer()
    @State private var session = ""
    @State private var visible = false
    @State private var loopToken: NSObjectProtocol?
    @State private var generation = 0

    var body: some View {
        PlayerLayerView(player: player, gravity: .resizeAspectFill)
            .opacity(visible ? 1 : 0)
            .allowsHitTesting(false)
            .accessibilityHidden(true)
            .task(id: taskKey) { await update() }
            .onChange(of: app.settings.discoverPreview) { _, _ in
                Task { await update() }
            }
            .onDisappear { stop() }
    }

    private var taskKey: String {
        "\(active)|\(scenePhase == .active)|\(app.settings.discoverPreview)"
    }

    private func update() async {
        generation += 1
        let ticket = generation
        let shouldRun = active && scenePhase == .active && app.settings.discoverPreview
        guard shouldRun else {
            stop()
            return
        }
        guard player.currentItem == nil else { return }
        if ProcessInfo.processInfo.isLowPowerModeEnabled {
            PlayerDiagnostics.log("hero preview skipped low power")
            return
        }
        do {
            let detail = try await app.api.detail(drama)
            guard ticket == generation else { return }
            guard let episode = detail.episodes.first(where: { $0.number == app.library.entry(for: drama.id)?.episode })
                ?? detail.episodes.first else { return }
            let plan = try await app.api.resolve(drama, episode: episode)
            guard ticket == generation, active, app.settings.discoverPreview else {
                await app.api.release(plan.session)
                return
            }
            let url: URL
            if plan.decryptionKey.isEmpty {
                guard let direct = plan.mediaURL else {
                    await app.api.release(plan.session)
                    return
                }
                url = direct
            } else {
                url = try await FFmpegDecoder.clearMedia(for: plan)
            }
            guard ticket == generation, active, app.settings.discoverPreview else {
                await app.api.release(plan.session)
                return
            }
            session = plan.session
            player.isMuted = true
            let item = AVPlayerItem(url: url)
            item.videoComposition = videoPictureComposition(
                asset: item.asset,
                box: PictureFilterBox(PictureAdjustments(
                    brightness: app.settings.pictureBrightness,
                    saturation: app.settings.pictureSaturation,
                    contrast: app.settings.pictureContrast,
                    sharpness: app.settings.pictureSharpness,
                    hue: app.settings.pictureHue,
                    temperature: app.settings.pictureTemperature,
                    vignette: app.settings.pictureVignette
                ))
            )
            player.replaceCurrentItem(with: item)
            player.play()
            visible = true
            PlayerDiagnostics.log("hero preview playing \(drama.id) episode=\(episode.number)")
            loopToken = NotificationCenter.default.addObserver(
                forName: AVPlayerItem.didPlayToEndTimeNotification,
                object: item,
                queue: .main
            ) { _ in
                MainActor.assumeIsolated {
                    player.seek(to: .zero)
                    player.play()
                }
            }
        } catch {
            PlayerDiagnostics.log("hero preview failed \(error.localizedDescription)")
        }
    }

    private func stop() {
        visible = false
        player.pause()
        player.replaceCurrentItem(with: nil)
        if let loopToken {
            NotificationCenter.default.removeObserver(loopToken)
            self.loopToken = nil
        }
        let current = session
        session = ""
        guard !current.isEmpty else { return }
        Task { await app.api.release(current) }
    }
}
