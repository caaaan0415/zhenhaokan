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
    var rate: Double = 1
    var playing: Bool = false
    var topInset: CGFloat = 10
    var bottomInset: CGFloat = 8
    var laneHeight: CGFloat = 30

    @State private var anchorMedia = 0.0
    @State private var anchorDate = Date()
    @State private var anchorRate = 1.0

    var body: some View {
        TimelineView(.animation(minimumInterval: playing ? 1.0 / 30.0 : nil, paused: !playing)) { context in
            GeometryReader { proxy in
                let media = playing
                    ? anchorMedia + context.date.timeIntervalSince(anchorDate) * max(anchorRate, 0)
                    : position
                let lanes = max(1, Int((proxy.size.height - topInset - bottomInset) / laneHeight))
                let now = media * 1000
                let visible = enabled
                    ? items.filter { now >= Double($0.timeMs) && now < Double($0.timeMs) + 8000 }
                    : []
                ZStack(alignment: .topLeading) {
                    ForEach(visible, id: \.id) { item in
                        let elapsed = now - Double(item.timeMs)
                        let progress = min(max(elapsed / 8000, 0), 1)
                        Text(item.text)
                            .font(.system(size: 17, weight: .bold))
                            .foregroundStyle(Color.white)
                            .shadow(color: .black.opacity(0.95), radius: 2, x: 0, y: 1)
                            .shadow(color: .black.opacity(0.65), radius: 4, x: 0, y: 0)
                            .fixedSize()
                            .offset(
                                x: proxy.size.width - progress * (proxy.size.width + 320),
                                y: topInset + CGFloat(danmakuLane(item.id, lanes)) * laneHeight
                            )
                            .opacity(progress >= 0.94 ? (1 - progress) / 0.06 : 1)
                    }
                }
                .frame(width: proxy.size.width, height: proxy.size.height, alignment: .topLeading)
                .clipped()
            }
        }
        .transaction { $0.disablesAnimations = true }
        .allowsHitTesting(false)
        .accessibilityHidden(true)
        .onAppear { snapAnchor(to: position) }
        .onChange(of: position) { old, new in
            let projected = anchorMedia + Date().timeIntervalSince(anchorDate) * (playing ? max(anchorRate, 0) : 0)
            if !playing || abs(new - old) > 0.8 || abs(new - projected) > 0.8 {
                snapAnchor(to: new)
            }
        }
        .onChange(of: playing) { _, _ in snapAnchor(to: position) }
        .onChange(of: rate) { _, _ in snapAnchor(to: position) }
    }

    private func snapAnchor(to media: Double) {
        anchorMedia = media
        anchorDate = .now
        anchorRate = rate
    }
}

private func danmakuLane(_ id: String, _ lanes: Int) -> Int {
    guard lanes > 1 else { return 0 }
    var hash: UInt64 = 1469598103934665603
    for byte in id.utf8 {
        hash ^= UInt64(byte)
        hash &*= 1099511628211
    }
    return Int(hash % UInt64(max(lanes, 1)))
}
