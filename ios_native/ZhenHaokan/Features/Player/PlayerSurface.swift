import AVFoundation
import CoreImage
import CoreText
import SwiftUI

#if os(iOS)
import UIKit

struct PlayerSurface: UIViewRepresentable {
    let player: AVPlayer
    var gravity: AVLayerVideoGravity = .resizeAspect
    var brightness: Double = 0.5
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
        view.playerLayer.filters = videoBrightnessFilters(brightness)
        onLayer?(view.playerLayer)
        context.coordinator.attached = true
        return view
    }

    func updateUIView(_ view: PlayerLayerUIView, context: Context) {
        if view.playerLayer.player !== player {
            view.playerLayer.player = player
        }
        view.playerLayer.videoGravity = gravity
        view.playerLayer.filters = videoBrightnessFilters(brightness)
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
    var brightness: Double = 0.5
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
        view.playerLayer.filters = videoBrightnessFilters(brightness)
        onLayer?(view.playerLayer)
        context.coordinator.attached = true
        return view
    }

    func updateNSView(_ view: PlayerLayerUIView, context: Context) {
        if view.playerLayer.player !== player {
            view.playerLayer.player = player
        }
        view.playerLayer.videoGravity = gravity
        view.playerLayer.filters = videoBrightnessFilters(brightness)
        view.relayoutPicture()
        if !context.coordinator.attached {
            onLayer?(view.playerLayer)
            context.coordinator.attached = true
        }
    }
}
#endif

func videoBrightnessFilters(_ value: Double) -> [CIFilter]? {
    guard abs(value - 0.5) > 0.001, let filter = CIFilter(name: "CIColorControls") else { return nil }
    filter.setValue(CGFloat((value - 0.5) * 0.8), forKey: kCIInputBrightnessKey)
    return [filter]
}

struct DanmakuOverlay: View {
    let items: [DanmakuItem]
    let player: AVPlayer
    let enabled: Bool
    var topInset: CGFloat = 10
    var bottomInset: CGFloat = 8
    var laneHeight: CGFloat = 46

    var body: some View {
        DanmakuStageRepresentable(
            items: enabled ? items : [],
            player: player,
            topInset: topInset,
            bottomInset: bottomInset,
            laneHeight: laneHeight
        )
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .allowsHitTesting(false)
        .accessibilityHidden(true)
    }
}

private struct DanmakuPlacement {
    var text: String
    var time: Double
    var width: CGFloat
    var lane: Int
}

private struct DanmakuBoard {
    private(set) var placements: [String: DanmakuPlacement] = [:]
    private var order: [String] = []
    private var measuredWidth: CGFloat = -1
    private var laneCount = 0

    mutating func sync(items: [DanmakuItem], width: CGFloat, lanes: Int) -> [String] {
        let widthChanged = abs(width - measuredWidth) > 0.5
        if widthChanged || lanes == 0 {
            placements.removeAll()
            order.removeAll()
        }
        measuredWidth = width
        laneCount = lanes
        guard lanes > 0, width > 1 else { return [] }
        let alive = Set(items.map(\.id))
        var removed: [String] = []
        order.removeAll { id in
            guard let placed = placements[id], alive.contains(id), placed.lane < lanes else {
                placements.removeValue(forKey: id)
                removed.append(id)
                return true
            }
            return false
        }
        let known = Set(order)
        let pending = items
            .filter { !known.contains($0.id) }
            .sorted { $0.timeMs < $1.timeMs }
        let speed = width / DanmakuStyle.travelSeconds
        for item in pending {
            let textWidth = DanmakuStyle.width(of: item.text)
            let start = Double(item.timeMs) / 1000
            let occupy = Double((textWidth + DanmakuStyle.gap) / speed)
            guard let lane = freeLane(start: start, occupy: occupy, lanes: lanes, speed: speed) else { continue }
            placements[item.id] = DanmakuPlacement(text: item.text, time: start, width: textWidth, lane: lane)
            order.append(item.id)
        }
        return removed
    }

    func lane(of id: String) -> DanmakuPlacement? { placements[id] }

    private func freeLane(start: Double, occupy: Double, lanes: Int, speed: CGFloat) -> Int? {
        for lane in 0..<lanes {
            var previousEnd = -Double.greatestFiniteMagnitude
            var nextStart = Double.greatestFiniteMagnitude
            for placed in placements.values where placed.lane == lane {
                let end = placed.time + Double((placed.width + DanmakuStyle.gap) / speed)
                if placed.time <= start {
                    previousEnd = max(previousEnd, end)
                } else {
                    nextStart = min(nextStart, placed.time)
                }
            }
            if previousEnd <= start + 0.03 && start + occupy <= nextStart + 0.03 {
                return lane
            }
        }
        return nil
    }
}

private enum DanmakuStyle {
    static let fontSize: CGFloat = 22
    static let gap: CGFloat = 40
    static let travelSeconds: CGFloat = 12
    static let maxHeightFraction: CGFloat = 0.2
    static let maxLanes = 3

    static func laneCount(height: CGFloat, top: CGFloat, bottom: CGFloat, laneHeight: CGFloat) -> Int {
        guard height > 1, laneHeight > 0 else { return 0 }
        let band = height * maxHeightFraction
        let available = max(0, height - top - bottom)
        return min(maxLanes, Int(min(band, available) / laneHeight))
    }

    static let fillColor = CGColor(srgbRed: 1, green: 1, blue: 1, alpha: 1)
    static let inkColor = CGColor(srgbRed: 0, green: 0, blue: 0, alpha: 1)

    static func font() -> DanmakuFont {
        #if os(iOS)
        UIFont.systemFont(ofSize: fontSize, weight: .bold)
        #else
        NSFont.systemFont(ofSize: fontSize, weight: .bold)
        #endif
    }

    static func measure(_ text: String) -> CGSize {
        let line = textLine(text, color: fillColor)
        var ascent: CGFloat = 0
        var descent: CGFloat = 0
        var leading: CGFloat = 0
        let textWidth = CGFloat(CTLineGetTypographicBounds(line, &ascent, &descent, &leading))
        return CGSize(
            width: max(ceil(textWidth) + 14, 16),
            height: max(ceil(ascent + descent) + 6, 16)
        )
    }

    static func width(of text: String) -> CGFloat { measure(text).width }

    static func raster(_ text: String, scale: CGFloat) -> (image: CGImage, size: CGSize)? {
        let scale = max(scale, 1)
        let size = measure(text)
        let pixelWidth = max(Int((size.width * scale).rounded(.up)), 1)
        let pixelHeight = max(Int((size.height * scale).rounded(.up)), 1)
        guard let context = CGContext(
            data: nil,
            width: pixelWidth,
            height: pixelHeight,
            bitsPerComponent: 8,
            bytesPerRow: 0,
            space: CGColorSpaceCreateDeviceRGB(),
            bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue
        ) else { return nil }
        context.interpolationQuality = .none
        context.setAllowsAntialiasing(true)
        context.setShouldAntialias(true)
        context.setAllowsFontSmoothing(false)
        context.setShouldSmoothFonts(false)
        context.setAllowsFontSubpixelPositioning(false)
        context.setShouldSubpixelPositionFonts(false)
        context.setAllowsFontSubpixelQuantization(true)
        context.setShouldSubpixelQuantizeFonts(true)
        context.scaleBy(x: scale, y: scale)
        context.textMatrix = .identity
        let fill = textLine(text, color: fillColor)
        let ink = textLine(text, color: inkColor)
        var ascent: CGFloat = 0
        var descent: CGFloat = 0
        var leading: CGFloat = 0
        let textWidth = CGFloat(CTLineGetTypographicBounds(fill, &ascent, &descent, &leading))
        let originX = max(0, (size.width - textWidth) / 2)
        let baseline = max(0, (size.height - (ascent + descent)) / 2) + descent
        let pixel = 1 / scale
        for shift in [CGPoint(x: -pixel, y: 0), CGPoint(x: pixel, y: 0), CGPoint(x: 0, y: -pixel), CGPoint(x: 0, y: pixel)] {
            context.textPosition = CGPoint(x: originX + shift.x, y: baseline + shift.y)
            CTLineDraw(ink, context)
        }
        context.textPosition = CGPoint(x: originX, y: baseline)
        CTLineDraw(fill, context)
        guard let image = context.makeImage() else { return nil }
        return (image, CGSize(width: CGFloat(pixelWidth) / scale, height: CGFloat(pixelHeight) / scale))
    }

    private static func textLine(_ text: String, color: CGColor) -> CTLine {
        let attributes: [CFString: Any] = [
            kCTFontAttributeName: font() as CTFont,
            kCTForegroundColorAttributeName: color,
        ]
        let string = CFAttributedStringCreate(kCFAllocatorDefault, text as CFString, attributes as CFDictionary)!
        return CTLineCreateWithAttributedString(string)
    }
}

private func danmakuSnap(_ value: CGFloat, scale: CGFloat) -> CGFloat {
    let scale = max(scale, 1)
    return (value * scale).rounded() / scale
}

#if os(iOS)
private typealias DanmakuFont = UIFont
#else
private typealias DanmakuFont = NSFont
#endif

private final class DanmakuTickProxy: NSObject {
    weak var owner: DanmakuTicking?
    @objc func step() { owner?.stepDanmaku() }
}

private protocol DanmakuTicking: AnyObject {
    func stepDanmaku()
}

#if os(iOS)
private struct DanmakuStageRepresentable: UIViewRepresentable {
    let items: [DanmakuItem]
    let player: AVPlayer
    var topInset: CGFloat
    var bottomInset: CGFloat
    var laneHeight: CGFloat

    func makeUIView(context: Context) -> DanmakuStageView { DanmakuStageView() }

    func updateUIView(_ view: DanmakuStageView, context: Context) {
        view.apply(items: items, player: player, topInset: topInset, bottomInset: bottomInset, laneHeight: laneHeight)
    }
}

private final class DanmakuGlyphBox: UIView {
    let comment: String
    private var drawnScale: CGFloat = 0
    private(set) var pointSize = CGSize(width: 16, height: 16)

    init(comment: String) {
        self.comment = comment
        super.init(frame: .zero)
        isUserInteractionEnabled = false
        isOpaque = false
        backgroundColor = .clear
        layer.contentsGravity = .resize
        layer.magnificationFilter = .nearest
        layer.minificationFilter = .nearest
        layer.allowsEdgeAntialiasing = false
    }

    required init?(coder: NSCoder) { nil }

    func prepare(scale: CGFloat) {
        let scale = max(scale, 1)
        guard abs(drawnScale - scale) > 0.01 else { return }
        guard let raster = DanmakuStyle.raster(comment, scale: scale) else { return }
        drawnScale = scale
        pointSize = raster.size
        layer.contentsScale = scale
        layer.contents = raster.image
    }
}

private final class DanmakuStageView: UIView, DanmakuTicking {
    private let proxy = DanmakuTickProxy()
    private var link: CADisplayLink?
    private var board = DanmakuBoard()
    private var labels: [String: DanmakuGlyphBox] = [:]
    private var items: [DanmakuItem] = []
    private var player: AVPlayer?
    private var topInset: CGFloat = 10
    private var bottomInset: CGFloat = 8
    private var laneHeight: CGFloat = 46
    private var placing = false

    override init(frame: CGRect) {
        super.init(frame: frame)
        isUserInteractionEnabled = false
        clipsToBounds = true
        backgroundColor = .clear
        proxy.owner = self
    }

    required init?(coder: NSCoder) { nil }

    isolated deinit { link?.invalidate() }

    override func didMoveToWindow() {
        super.didMoveToWindow()
        if window == nil {
            link?.invalidate()
            link = nil
        } else if link == nil {
            let next = CADisplayLink(target: proxy, selector: #selector(DanmakuTickProxy.step))
            next.add(to: .main, forMode: .common)
            link = next
        }
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        guard !placing else { return }
        _ = board.sync(items: items, width: bounds.width, lanes: laneCount)
        stepDanmaku()
    }

    func apply(items: [DanmakuItem], player: AVPlayer, topInset: CGFloat, bottomInset: CGFloat, laneHeight: CGFloat) {
        self.player = player
        let insetsChanged = topInset != self.topInset || bottomInset != self.bottomInset || laneHeight != self.laneHeight
        self.topInset = topInset
        self.bottomInset = bottomInset
        self.laneHeight = laneHeight
        guard items != self.items || insetsChanged else { return }
        self.items = items
        let removed = board.sync(items: items, width: bounds.width, lanes: laneCount)
        drop(removed)
        stepDanmaku()
    }

    func stepDanmaku() {
        guard !placing else { return }
        guard bounds.width > 1, let time = mediaTime() else {
            hideAll()
            return
        }
        placing = true
        defer { placing = false }
        let speed = bounds.width / DanmakuStyle.travelSeconds
        var seen = Set<String>()
        CATransaction.begin()
        CATransaction.setDisableActions(true)
        for id in board.placements.keys {
            guard let placed = board.lane(of: id) else { continue }
            let travel = (bounds.width + placed.width) / speed
            let x = bounds.width - CGFloat(time - placed.time) * speed
            guard time + 0.05 >= placed.time, time <= placed.time + Double(travel) + 0.05 else { continue }
            guard x < bounds.width + 4, x + placed.width > -4 else { continue }
            seen.insert(id)
            let label = labels[id] ?? makeLabel(placed.text, id: id)
            let scale = screenScale
            label.prepare(scale: scale)
            let size = label.pointSize
            let slotY = topInset + CGFloat(placed.lane) * laneHeight
            let y = danmakuSnap(slotY + max(0, (laneHeight - 4 - size.height) / 2), scale: scale)
            label.frame = CGRect(x: danmakuSnap(x, scale: scale), y: y, width: size.width, height: size.height)
            if label.superview == nil { addSubview(label) }
        }
        CATransaction.commit()
        drop(labels.keys.filter { !seen.contains($0) })
    }

    private var laneCount: Int {
        DanmakuStyle.laneCount(height: bounds.height, top: topInset, bottom: bottomInset, laneHeight: laneHeight)
    }

    private var screenScale: CGFloat {
        let scale = window?.screen.scale ?? traitCollection.displayScale
        return scale > 0 ? scale : 2
    }

    private func mediaTime() -> Double? {
        guard let seconds = player?.currentTime().seconds, seconds.isFinite else { return nil }
        return seconds
    }

    private func makeLabel(_ text: String, id: String) -> DanmakuGlyphBox {
        let label = DanmakuGlyphBox(comment: text)
        label.prepare(scale: screenScale)
        labels[id] = label
        return label
    }

    private func drop(_ ids: some Sequence<String>) {
        for id in ids {
            labels[id]?.removeFromSuperview()
            labels.removeValue(forKey: id)
        }
    }

    private func hideAll() {
        drop(Array(labels.keys))
    }
}
#else
private struct DanmakuStageRepresentable: NSViewRepresentable {
    let items: [DanmakuItem]
    let player: AVPlayer
    var topInset: CGFloat
    var bottomInset: CGFloat
    var laneHeight: CGFloat

    func makeNSView(context: Context) -> DanmakuStageView { DanmakuStageView() }

    func updateNSView(_ view: DanmakuStageView, context: Context) {
        view.apply(items: items, player: player, topInset: topInset, bottomInset: bottomInset, laneHeight: laneHeight)
    }
}

private final class DanmakuGlyphBox: NSView {
    let comment: String
    private var drawnScale: CGFloat = 0
    private(set) var pointSize = CGSize(width: 16, height: 16)

    init(comment: String) {
        self.comment = comment
        super.init(frame: .zero)
        wantsLayer = true
        layerContentsRedrawPolicy = .never
        layer?.contentsGravity = .resize
        layer?.magnificationFilter = .nearest
        layer?.minificationFilter = .nearest
        layer?.allowsEdgeAntialiasing = false
    }

    required init?(coder: NSCoder) { nil }

    override var isFlipped: Bool { true }

    func prepare(scale: CGFloat) {
        let scale = max(scale, 1)
        guard abs(drawnScale - scale) > 0.01 else { return }
        guard let raster = DanmakuStyle.raster(comment, scale: scale) else { return }
        drawnScale = scale
        pointSize = raster.size
        layer?.contentsScale = scale
        layer?.contents = raster.image
    }
}

private final class DanmakuStageView: NSView, DanmakuTicking {
    private let proxy = DanmakuTickProxy()
    private var link: CADisplayLink?
    private var board = DanmakuBoard()
    private var labels: [String: DanmakuGlyphBox] = [:]
    private var items: [DanmakuItem] = []
    private var player: AVPlayer?
    private var topInset: CGFloat = 10
    private var bottomInset: CGFloat = 8
    private var laneHeight: CGFloat = 46
    private var placing = false

    override var isFlipped: Bool { true }

    override init(frame frameRect: NSRect) {
        super.init(frame: frameRect)
        wantsLayer = true
        layer?.backgroundColor = NSColor.clear.cgColor
        layer?.masksToBounds = true
        proxy.owner = self
    }

    required init?(coder: NSCoder) { nil }

    isolated deinit { link?.invalidate() }

    override func viewDidMoveToWindow() {
        super.viewDidMoveToWindow()
        if window == nil {
            link?.invalidate()
            link = nil
        } else if link == nil {
            let next = displayLink(target: proxy, selector: #selector(DanmakuTickProxy.step))
            next.add(to: .main, forMode: .common)
            link = next
        }
    }

    override func layout() {
        super.layout()
        guard !placing else { return }
        _ = board.sync(items: items, width: bounds.width, lanes: laneCount)
        stepDanmaku()
    }

    func apply(items: [DanmakuItem], player: AVPlayer, topInset: CGFloat, bottomInset: CGFloat, laneHeight: CGFloat) {
        self.player = player
        let insetsChanged = topInset != self.topInset || bottomInset != self.bottomInset || laneHeight != self.laneHeight
        self.topInset = topInset
        self.bottomInset = bottomInset
        self.laneHeight = laneHeight
        guard items != self.items || insetsChanged else { return }
        self.items = items
        let removed = board.sync(items: items, width: bounds.width, lanes: laneCount)
        drop(removed)
        stepDanmaku()
    }

    func stepDanmaku() {
        guard !placing else { return }
        guard bounds.width > 1, let time = mediaTime() else {
            hideAll()
            return
        }
        placing = true
        defer { placing = false }
        let speed = bounds.width / DanmakuStyle.travelSeconds
        var seen = Set<String>()
        CATransaction.begin()
        CATransaction.setDisableActions(true)
        for id in board.placements.keys {
            guard let placed = board.lane(of: id) else { continue }
            let travel = (bounds.width + placed.width) / speed
            let x = bounds.width - CGFloat(time - placed.time) * speed
            guard time + 0.05 >= placed.time, time <= placed.time + Double(travel) + 0.05 else { continue }
            guard x < bounds.width + 4, x + placed.width > -4 else { continue }
            seen.insert(id)
            let label = labels[id] ?? makeLabel(placed.text, id: id)
            let scale = screenScale
            label.prepare(scale: scale)
            let size = label.pointSize
            let slotY = topInset + CGFloat(placed.lane) * laneHeight
            let y = danmakuSnap(slotY + max(0, (laneHeight - 4 - size.height) / 2), scale: scale)
            label.frame = CGRect(x: danmakuSnap(x, scale: scale), y: y, width: size.width, height: size.height)
            if label.superview == nil { addSubview(label) }
        }
        CATransaction.commit()
        drop(labels.keys.filter { !seen.contains($0) })
    }

    private var laneCount: Int {
        DanmakuStyle.laneCount(height: bounds.height, top: topInset, bottom: bottomInset, laneHeight: laneHeight)
    }

    private var screenScale: CGFloat {
        let scale = window?.backingScaleFactor ?? NSScreen.main?.backingScaleFactor ?? 2
        return scale > 0 ? scale : 2
    }

    private func mediaTime() -> Double? {
        guard let seconds = player?.currentTime().seconds, seconds.isFinite else { return nil }
        return seconds
    }

    private func makeLabel(_ text: String, id: String) -> DanmakuGlyphBox {
        let label = DanmakuGlyphBox(comment: text)
        label.prepare(scale: screenScale)
        labels[id] = label
        return label
    }

    private func drop(_ ids: some Sequence<String>) {
        for id in ids {
            labels[id]?.removeFromSuperview()
            labels.removeValue(forKey: id)
        }
    }

    private func hideAll() {
        drop(Array(labels.keys))
    }
}
#endif
