import AVFoundation
import CoreImage
import CoreText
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
        view.relayoutPicture()
        if !context.coordinator.attached {
            onLayer?(view.playerLayer)
            context.coordinator.attached = true
        }
    }
}
#endif

// 画面调整：每项 0…1、中性点 0.5；全中性返回 nil，跳过滤镜链。
struct PictureAdjustments: Equatable {
    var brightness = 0.5
    var saturation = 0.5
    var contrast = 0.5
    var sharpness = 0.5
    var hue = 0.5
    var temperature = 0.5
    var vignette = 0.5

    var isNeutral: Bool {
        abs(brightness - 0.5) < 0.001 && abs(saturation - 0.5) < 0.001 && abs(contrast - 0.5) < 0.001
            && abs(sharpness - 0.5) < 0.001 && abs(hue - 0.5) < 0.001
            && abs(temperature - 0.5) < 0.001 && abs(vignette - 0.5) < 0.001
    }
}

// 逐帧滤镜的当前值；拖动时只改这里，不用重建 videoComposition。
final class PictureFilterBox: @unchecked Sendable {
    private let lock = NSLock()
    private var adjustments: PictureAdjustments

    init(_ adjustments: PictureAdjustments) {
        self.adjustments = adjustments
    }

    var current: PictureAdjustments {
        lock.lock()
        defer { lock.unlock() }
        return adjustments
    }

    func update(_ next: PictureAdjustments) {
        lock.lock()
        adjustments = next
        lock.unlock()
    }
}

#if !targetEnvironment(simulator)
private let pictureContext = CIContext(options: [.cacheIntermediates: false])
#endif

// AVPlayerLayer 的 filters 在播放器直通渲染路径上不生效，画面调整改走 videoComposition 逐帧滤镜。
func videoPictureComposition(asset: AVAsset, box: PictureFilterBox) -> AVVideoComposition? {
    #if targetEnvironment(simulator)
    // 模拟器上逐帧 CI 滤镜会让 HEVC item 直接失败（这项操作无法完成），开发预览跳过滤镜链。
    return nil
    #else
    guard !asset.tracks(withMediaType: .video).isEmpty else { return nil }
    return AVVideoComposition(asset: asset) { request in
        let source = request.sourceImage
        let adjustments = box.current
        guard !adjustments.isNeutral, let filters = videoPictureFilters(adjustments) else {
            request.finish(with: source, context: nil)
            return
        }
        var image = source.clampedToExtent()
        for filter in filters {
            filter.setValue(image, forKey: kCIInputImageKey)
            image = filter.outputImage ?? image
        }
        request.finish(with: image.cropped(to: source.extent), context: pictureContext)
    }
    #endif
}

func videoPictureFilters(_ adjustments: PictureAdjustments) -> [CIFilter]? {
    var filters: [CIFilter] = []
    if abs(adjustments.brightness - 0.5) > 0.001 || abs(adjustments.saturation - 0.5) > 0.001 || abs(adjustments.contrast - 0.5) > 0.001 {
        if let color = CIFilter(name: "CIColorControls") {
            color.setValue(CGFloat((adjustments.brightness - 0.5) * 0.8), forKey: kCIInputBrightnessKey)
            color.setValue(CGFloat(adjustments.saturation * 2), forKey: kCIInputSaturationKey)
            color.setValue(CGFloat(adjustments.contrast * 2), forKey: kCIInputContrastKey)
            filters.append(color)
        }
    }
    if adjustments.sharpness > 0.501, let sharpen = CIFilter(name: "CISharpenLuminance") {
        sharpen.setValue(CGFloat((adjustments.sharpness - 0.5) * 2), forKey: "inputSharpness")
        filters.append(sharpen)
    }
    if abs(adjustments.hue - 0.5) > 0.001, let hue = CIFilter(name: "CIHueAdjust") {
        hue.setValue(CGFloat((adjustments.hue - 0.5) * .pi / 3), forKey: "inputAngle")
        filters.append(hue)
    }
    if abs(adjustments.temperature - 0.5) > 0.001,
       let temperature = CIFilter(name: "CITemperatureAndTint") {
        let delta = CGFloat(abs(adjustments.temperature - 0.5)) * 0.4
        let neutral = CIVector(x: 6500, y: 0)
        let targetTemperature = min(max(6500 + (adjustments.temperature < 0.5 ? -1 : 1) * Double(delta) * 12000, 1000), 20000)
        let target = CIVector(x: targetTemperature, y: 0)
        temperature.setValue(neutral, forKey: "inputNeutral")
        temperature.setValue(target, forKey: "inputTargetNeutral")
        filters.append(temperature)
    }
    if adjustments.vignette > 0.501, let vignette = CIFilter(name: "CIVignette") {
        vignette.setValue(CGFloat((adjustments.vignette - 0.5) * 2), forKey: "inputIntensity")
        filters.append(vignette)
    }
    return filters.isEmpty ? nil : filters
}

struct DanmakuOverlay: View {
    let items: [DanmakuItem]
    let player: AVPlayer
    let enabled: Bool
    var topInset: CGFloat = 10
    var bottomInset: CGFloat = 8
    var laneHeight: CGFloat = 34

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
    static let rasterRevision = 2
    static let fontSize: CGFloat = 24
    static let gap: CGFloat = 24
    static let travelSeconds: CGFloat = 12
    static let maxHeightFraction: CGFloat = 0.25
    static let maxLanes = 3

    static func laneCount(height: CGFloat, top: CGFloat, bottom: CGFloat, laneHeight: CGFloat) -> Int {
        guard height > 1, laneHeight > 0 else { return 0 }
        let band = height * maxHeightFraction
        let available = max(0, height - top - bottom)
        return min(maxLanes, Int(min(band, available) / laneHeight))
    }

    static let fillColor = CGColor(srgbRed: 1, green: 1, blue: 1, alpha: 1)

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
            width: max(ceil(textWidth) + 12, 18),
            height: max(ceil(ascent + descent) + 10, 18)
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
        context.setAllowsFontSmoothing(true)
        context.setShouldSmoothFonts(true)
        context.setAllowsFontSubpixelPositioning(true)
        context.setShouldSubpixelPositionFonts(true)
        context.setAllowsFontSubpixelQuantization(false)
        context.setShouldSubpixelQuantizeFonts(false)
        context.scaleBy(x: scale, y: scale)
        context.textMatrix = .identity
        let textBounds = CTLineGetBoundsWithOptions(textLine(text, color: fillColor), .useGlyphPathBounds)
        let textWidth = CGFloat(ceil(textBounds.width))
        let textHeight = CGFloat(ceil(textBounds.height))
        let pointWidth = CGFloat(pixelWidth) / scale
        let pointHeight = CGFloat(pixelHeight) / scale
        let originX = max(0, (pointWidth - textWidth) / 2 - textBounds.minX)
        let baseline = max(0, (pointHeight - textHeight) / 2 - textBounds.minY)
        let fill = textLine(text, color: fillColor)
        // 纯白填充 + 后方柔化阴影：白字保持 100% 白，阴影只压住发亮的画面。
        context.setShadow(offset: CGSize(width: 0, height: -1), blur: 2.5,
                          color: CGColor(srgbRed: 0, green: 0, blue: 0, alpha: 0.55))
        context.textPosition = CGPoint(x: originX, y: baseline)
        CTLineDraw(fill, context)
        context.setShadow(offset: .zero, blur: 0, color: nil)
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
        layer.magnificationFilter = .linear
        layer.minificationFilter = .linear
        layer.allowsEdgeAntialiasing = true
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
    private var laneHeight: CGFloat = 34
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
    private var laneHeight: CGFloat = 34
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
