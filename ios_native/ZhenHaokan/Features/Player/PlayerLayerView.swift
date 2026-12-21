import AVFoundation
import AVKit
import SwiftUI

#if os(iOS)
import UIKit
import MediaPlayer
typealias PlayerLayerHostView = UIView
#else
import AppKit
typealias PlayerLayerHostView = NSView
#endif

final class PlayerLayerUIView: PlayerLayerHostView {
    #if os(iOS)
    override class var layerClass: AnyClass { AVPlayerLayer.self }
    var playerLayer: AVPlayerLayer { layer as! AVPlayerLayer }
    #else
    private let playerLayerStorage = AVPlayerLayer()
    private var frameObservers: [NSObjectProtocol] = []
    private var placing = false
    private var settleGeneration = 0
    var playerLayer: AVPlayerLayer { playerLayerStorage }

    override init(frame frameRect: NSRect) {
        super.init(frame: frameRect)
        wantsLayer = true
        layer?.masksToBounds = true
        playerLayerStorage.frame = CGRect(origin: .zero, size: bounds.size)
        layer?.addSublayer(playerLayerStorage)
    }

    @available(*, unavailable)
    required init?(coder: NSCoder) {
        fatalError("init(coder:) has not been implemented")
    }

    override func layout() {
        super.layout()
        fillSuperviewWhenFullscreen()
        placePlayerLayer()
    }

    override func viewDidMoveToWindow() {
        super.viewDidMoveToWindow()
        clearFrameObservers()
        guard let window else { return }
        let names: [Notification.Name] = [
            NSWindow.didEnterFullScreenNotification,
            NSWindow.didExitFullScreenNotification,
            NSWindow.didResizeNotification,
            NSWindow.didEndLiveResizeNotification,
        ]
        frameObservers = names.map { name in
            NotificationCenter.default.addObserver(forName: name, object: window, queue: .main) { [weak self] _ in
                self?.fillSuperviewWhenFullscreen()
                self?.placePlayerLayer()
                self?.forceWindowLayout()
                self?.scheduleSettle()
            }
        }
    }

    // 全屏切换后 SwiftUI 的内容树可能停在旧布局上，强制重排一次。
    private func forceWindowLayout() {
        guard let window else { return }
        window.contentView?.needsLayout = true
        window.contentView?.layoutSubtreeIfNeeded()
    }

    func relayoutPicture() {
        fillSuperviewWhenFullscreen()
        placePlayerLayer()
    }

    private func clearFrameObservers() {
        for observer in frameObservers {
            NotificationCenter.default.removeObserver(observer)
        }
        frameObservers.removeAll()
    }

    private func scheduleSettle() {
        settleGeneration += 1
        let generation = settleGeneration
        for delay in [0.35, 0.7] {
            DispatchQueue.main.asyncAfter(deadline: .now() + delay) { [weak self] in
                guard let self, self.settleGeneration == generation else { return }
                self.fillSuperviewWhenFullscreen()
                self.placePlayerLayer()
            }
        }
    }

    private func fillSuperviewWhenFullscreen() {
        guard !placing else { return }
        guard window?.styleMask.contains(.fullScreen) == true, let superview else { return }
        let target = superview.bounds
        guard rectMismatch(frame, target, tolerance: 1) else { return }
        placing = true
        frame = target
        placing = false
    }

    private func placePlayerLayer() {
        CATransaction.begin()
        CATransaction.setDisableActions(true)
        if !placing, bounds.origin != .zero {
            placing = true
            setBoundsOrigin(.zero)
            placing = false
        }
        playerLayerStorage.frame = CGRect(origin: .zero, size: bounds.size)
        CATransaction.commit()
    }

    isolated deinit {
        for observer in frameObservers {
            NotificationCenter.default.removeObserver(observer)
        }
    }
    #endif
}

struct PlayerLayerView: View {
    let player: AVPlayer
    var gravity: AVLayerVideoGravity = .resizeAspect

    var body: some View {
        PlayerSurface(player: player, gravity: gravity)
    }
}

#if os(iOS)
struct AirPlayButton: UIViewRepresentable {
    func makeUIView(context: Context) -> AVRoutePickerView {
        let view = AVRoutePickerView()
        view.tintColor = UIColor(Palette.textPrimary)
        view.activeTintColor = UIColor(Palette.amber)
        view.prioritizesVideoDevices = true
        return view
    }

    func updateUIView(_ view: AVRoutePickerView, context: Context) {}
}
#else
struct AirPlayButton: View {
    var body: some View {
        Image(systemName: "airplayvideo")
            .font(.system(size: 16, weight: .semibold))
            .foregroundStyle(Palette.textPrimary)
            .frame(width: 34, height: 30)
    }
}
#endif

#if os(iOS)
@MainActor
final class SystemVolumeBridge {
    private weak var host: MPVolumeView?
    private var retryScheduled = false

    var slider: UISlider? {
        host?.subviews.compactMap { $0 as? UISlider }.first
    }

    var current: Double {
        guard let slider else { return 1 }
        return Double(slider.value)
    }

    func attach(_ view: MPVolumeView) {
        host = view
    }

    func set(_ value: Double) {
        let clamped = Float(min(max(value, 0), 1))
        if let slider {
            slider.setValue(clamped, animated: false)
            if abs(Double(slider.value) - Double(clamped)) > 0.02 {
                retry(clamped)
            }
        } else {
            retry(clamped)
        }
    }

    private func retry(_ value: Float) {
        guard !retryScheduled else { return }
        retryScheduled = true
        Task { [weak self] in
            guard let self else { return }
            self.retryScheduled = false
            if let slider {
                slider.setValue(value, animated: false)
            }
        }
    }
}

struct SystemVolumeHost: UIViewRepresentable {
    let bridge: SystemVolumeBridge

    func makeUIView(context: Context) -> MPVolumeView {
        let view = MPVolumeView(frame: CGRect(x: 0, y: 0, width: 2, height: 2))
        bridge.attach(view)
        return view
    }

    func updateUIView(_ view: MPVolumeView, context: Context) {}
}
#endif
