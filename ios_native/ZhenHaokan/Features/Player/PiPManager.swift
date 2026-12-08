import AVFoundation
import AVKit

#if os(iOS)
import UIKit
#endif

@MainActor
@Observable
final class PiPManager: NSObject, AVPictureInPictureControllerDelegate {
    private(set) var isActive = false
    private(set) var isPossible = false
    var failureMessage = ""

    private var controller: AVPictureInPictureController?
    private weak var layer: AVPlayerLayer?

    func attach(layer newLayer: AVPlayerLayer) {
        guard layer !== newLayer else { return }
        layer = newLayer
        PlayerDiagnostics.log("pip attach layer")
        rebuild()
    }

    private func rebuild() {
        controller?.delegate = nil
        controller = nil
        isPossible = false
        guard let layer, layer.player != nil else { return }
        guard AVPictureInPictureController.isPictureInPictureSupported() else { return }
        activateAudioSession()
        let source = AVPictureInPictureController.ContentSource(playerLayer: layer)
        let controller = AVPictureInPictureController(contentSource: source)
        controller.delegate = self
        #if os(iOS)
        controller.canStartPictureInPictureAutomaticallyFromInline = true
        #endif
        self.controller = controller
        isPossible = true
        PlayerDiagnostics.log("pip controller ready")
    }

    @discardableResult
    func toggle() -> Bool {
        guard let controller else {
            failureMessage = "画中画还没有准备好，请先播放一两秒再试"
            return false
        }
        if controller.isPictureInPictureActive {
            PlayerDiagnostics.log("pip stop")
            controller.stopPictureInPicture()
            return true
        }
        PlayerDiagnostics.log("pip start possible=\(controller.isPictureInPicturePossible)")
        activateAudioSession()
        controller.startPictureInPicture()
        return true
    }

    func stop() {
        controller?.stopPictureInPicture()
    }

    private func activateAudioSession() {
        #if os(iOS)
        let session = AVAudioSession.sharedInstance()
        try? session.setCategory(.playback, mode: .moviePlayback, options: [])
        try? session.setActive(true)
        #endif
    }

    nonisolated func pictureInPictureControllerDidStartPictureInPicture(_ controller: AVPictureInPictureController) {
        Task { @MainActor in
            isActive = true
            failureMessage = ""
            PlayerDiagnostics.log("pip did start")
        }
    }

    nonisolated func pictureInPictureControllerDidStopPictureInPicture(_ controller: AVPictureInPictureController) {
        Task { @MainActor in
            isActive = false
            PlayerDiagnostics.log("pip did stop")
        }
    }

    nonisolated func pictureInPictureController(
        _ controller: AVPictureInPictureController,
        failedToStartPictureInPictureWithError error: Error
    ) {
        Task { @MainActor in
            isActive = false
            failureMessage = "画中画启动失败：\(error.localizedDescription)"
            PlayerDiagnostics.log("pip failed: \(error.localizedDescription)")
        }
    }

    nonisolated func pictureInPictureController(
        _ controller: AVPictureInPictureController,
        restoreUserInterfaceForPictureInPictureStopWithCompletionHandler completionHandler: @escaping (Bool) -> Void
    ) {
        completionHandler(true)
    }
}
