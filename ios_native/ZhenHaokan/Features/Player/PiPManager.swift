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
    private var layer: AVPlayerLayer?
    private var pendingLayer: AVPlayerLayer?
    private var transitioning = false

    private func finishTransition() {
        transitioning = false
        isActive = false
        if let pendingLayer {
            self.pendingLayer = nil
            attach(layer: pendingLayer)
        }
    }

    func attach(layer newLayer: AVPlayerLayer) {
        guard layer !== newLayer else {
            pendingLayer = nil
            return
        }
        if transitioning || isActive || controller?.isPictureInPictureActive == true {
            pendingLayer = newLayer
            PlayerDiagnostics.log("pip defer layer change")
            return
        }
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
        guard controller.isPictureInPicturePossible else {
            failureMessage = "画中画尚未就绪"
            return false
        }
        transitioning = true
        controller.startPictureInPicture()
        return true
    }

    func stop() {
        controller?.stopPictureInPicture()
    }

    private func activateAudioSession() {
        PlaybackAudio.activate(force: false)
    }

    nonisolated func pictureInPictureControllerWillStartPictureInPicture(_ controller: AVPictureInPictureController) {
        let sourceID = ObjectIdentifier(controller)
        Task { @MainActor in
            guard let current = self.controller, ObjectIdentifier(current) == sourceID else { return }
            transitioning = true
            PlayerDiagnostics.log("pip will start")
        }
    }

    nonisolated func pictureInPictureControllerDidStartPictureInPicture(_ controller: AVPictureInPictureController) {
        let sourceID = ObjectIdentifier(controller)
        Task { @MainActor in
            guard let current = self.controller, ObjectIdentifier(current) == sourceID else { return }
            transitioning = false
            isActive = true
            failureMessage = ""
            PlayerDiagnostics.log("pip did start")
        }
    }

    nonisolated func pictureInPictureControllerDidStopPictureInPicture(_ controller: AVPictureInPictureController) {
        let sourceID = ObjectIdentifier(controller)
        Task { @MainActor in
            guard let current = self.controller, ObjectIdentifier(current) == sourceID else { return }
            PlayerDiagnostics.log("pip did stop")
            finishTransition()
        }
    }

    nonisolated func pictureInPictureController(
        _ controller: AVPictureInPictureController,
        failedToStartPictureInPictureWithError error: Error
    ) {
        let sourceID = ObjectIdentifier(controller)
        Task { @MainActor in
            guard let current = self.controller, ObjectIdentifier(current) == sourceID else { return }
            finishTransition()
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
