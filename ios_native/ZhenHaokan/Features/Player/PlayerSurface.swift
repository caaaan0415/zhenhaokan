import AVFoundation
import SwiftUI

#if os(iOS)
import UIKit

struct PlayerSurface: UIViewRepresentable {
    let player: AVPlayer
    var gravity: AVLayerVideoGravity = .resizeAspect
    var onLayer: ((AVPlayerLayer) -> Void)?

    final class Coordinator {
        var attached = false
    }

    func makeCoordinator() -> Coordinator { Coordinator() }

    func makeUIView(context: Context) -> PlayerLayerUIView {
        let view = PlayerLayerUIView()
        view.backgroundColor = .clear
        view.playerLayer.backgroundColor = UIColor.clear.cgColor
        view.playerLayer.player = player
        view.playerLayer.videoGravity = gravity
        onLayer?(view.playerLayer)
        context.coordinator.attached = true
        return view
    }

    func updateUIView(_ view: PlayerLayerUIView, context: Context) {
        if view.playerLayer.player !== player {
            view.playerLayer.player = player
        }
        view.playerLayer.videoGravity = gravity
        if !context.coordinator.attached {
            onLayer?(view.playerLayer)
            context.coordinator.attached = true
        }
    }
}
#else
import AppKit

struct PlayerSurface: NSViewRepresentable {
    let player: AVPlayer
    var gravity: AVLayerVideoGravity = .resizeAspect
    var onLayer: ((AVPlayerLayer) -> Void)?

    final class Coordinator {
        var attached = false
    }

    func makeCoordinator() -> Coordinator { Coordinator() }

    func makeNSView(context: Context) -> PlayerLayerUIView {
        let view = PlayerLayerUIView()
        view.wantsLayer = true
        view.playerLayer.player = player
        view.playerLayer.videoGravity = gravity
        onLayer?(view.playerLayer)
        context.coordinator.attached = true
        return view
    }

    func updateNSView(_ view: PlayerLayerUIView, context: Context) {
        if view.playerLayer.player !== player {
            view.playerLayer.player = player
        }
        view.playerLayer.videoGravity = gravity
        if !context.coordinator.attached {
            onLayer?(view.playerLayer)
            context.coordinator.attached = true
        }
    }
}
#endif

struct DanmakuOverlay: View {
    let items: [DanmakuItem]
    let position: Double
    let enabled: Bool
    var topInset: CGFloat = 10
    var bottomInset: CGFloat = 8
    var laneHeight: CGFloat = 30

    private var visible: [DanmakuItem] {
        guard enabled else { return [] }
        let now = position * 1000
        return items.filter { now >= Double($0.timeMs) && now < Double($0.timeMs) + 8000 }
    }

    var body: some View {
        GeometryReader { proxy in
            let lanes = max(1, Int((proxy.size.height - topInset - bottomInset) / laneHeight))
            ZStack(alignment: .topLeading) {
                ForEach(Array(visible.enumerated()), id: \.element.id) { index, item in
                    let elapsed = position * 1000 - Double(item.timeMs)
                    let progress = min(max(elapsed / 8000, 0), 1)
                    Text(item.text)
                        .font(.system(size: 17, weight: .bold))
                        .foregroundStyle(Color.white)
                        .shadow(color: .black.opacity(0.95), radius: 2, x: 0, y: 1)
                        .shadow(color: .black.opacity(0.65), radius: 4, x: 0, y: 0)
                        .fixedSize()
                        .offset(
                            x: proxy.size.width - progress * (proxy.size.width + 320),
                            y: topInset + CGFloat(index % lanes) * laneHeight
                        )
                        .opacity(progress >= 0.94 ? (1 - progress) / 0.06 : 1)
                }
            }
            .frame(width: proxy.size.width, height: proxy.size.height, alignment: .topLeading)
            .clipped()
        }
        .allowsHitTesting(false)
        .accessibilityHidden(true)
    }
}
