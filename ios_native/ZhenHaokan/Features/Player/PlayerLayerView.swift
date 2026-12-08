import AVFoundation
import AVKit
import SwiftUI

#if os(iOS)
import UIKit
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
    var playerLayer: AVPlayerLayer { playerLayerStorage }

    override init(frame frameRect: NSRect) {
        super.init(frame: frameRect)
        wantsLayer = true
        playerLayerStorage.frame = bounds
        playerLayerStorage.autoresizingMask = [.layerWidthSizable, .layerHeightSizable]
        layer?.addSublayer(playerLayerStorage)
    }

    @available(*, unavailable)
    required init?(coder: NSCoder) {
        fatalError("init(coder:) has not been implemented")
    }

    override func layout() {
        super.layout()
        playerLayerStorage.frame = bounds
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
