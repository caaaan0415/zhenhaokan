import AVFoundation
import AVKit
import SwiftUI

#if os(iOS)
import UIKit
typealias PlatformImage = UIImage
#else
import AppKit
typealias PlatformImage = NSImage
#endif

@MainActor
final class CoverStore {
    static let shared = CoverStore()

    #if os(iOS)
    private let cache = NSCache<NSString, UIImage>()
    #else
    private let cache = NSCache<NSString, NSImage>()
    #endif
    private var tasks: [String: Task<PlatformImage?, Never>] = [:]

    init() {
        cache.countLimit = 220
    }

    func cached(for drama: Drama, maxPixel: CGFloat = 1000) -> PlatformImage? {
        cache.object(forKey: Self.key(drama, maxPixel) as NSString)
    }

    func image(for drama: Drama, maxPixel: CGFloat = 1000) async -> PlatformImage? {
        let key = Self.key(drama, maxPixel)
        if let cached = cache.object(forKey: key as NSString) { return cached }
        if let running = tasks[key] { return await running.value }
        let task = Task.detached(priority: .utility) { () -> PlatformImage? in
            await Self.load(drama, maxPixel: maxPixel)
        }
        tasks[key] = task
        let image = await task.value
        tasks[key] = nil
        if let image {
            cache.setObject(image, forKey: key as NSString)
        }
        return image
    }

    private static func key(_ drama: Drama, _ maxPixel: CGFloat) -> String {
        "\(drama.id)|\(drama.cover)|\(Int(maxPixel))"
    }

    private nonisolated static func load(_ drama: Drama, maxPixel: CGFloat) async -> PlatformImage? {
        do {
            let cover = try await CoreAPI.shared.cover(drama)
            if let image = decode(path: cover.path, maxPixel: maxPixel) {
                return image
            }
            if cover.heic {
                let prepared = try await CoreAPI.shared.prepareCover(drama)
                if let image = decode(path: prepared.path, maxPixel: maxPixel) {
                    return image
                }
            }
        } catch {
            AppLog.app.debug("海报读取失败: \(error.localizedDescription, privacy: .public)")
        }
        return nil
    }

    nonisolated static func decode(path: String, maxPixel: CGFloat) -> PlatformImage? {
        guard !path.isEmpty, let data = try? Data(contentsOf: URL(fileURLWithPath: path)) else { return nil }
        return downsample(data: data, maxPixel: maxPixel)
    }

    nonisolated static func downsample(data: Data, maxPixel: CGFloat) -> PlatformImage? {
        guard let source = CGImageSourceCreateWithData(data as CFData, nil) else { return nil }
        let options: [CFString: Any] = [
            kCGImageSourceCreateThumbnailFromImageAlways: true,
            kCGImageSourceCreateThumbnailWithTransform: true,
            kCGImageSourceShouldCacheImmediately: true,
            kCGImageSourceThumbnailMaxPixelSize: maxPixel,
        ]
        guard let cgImage = CGImageSourceCreateThumbnailAtIndex(source, 0, options as CFDictionary) else {
            if let image = PlatformImage(data: data) { return image }
            return nil
        }
        #if os(iOS)
        return UIImage(cgImage: cgImage)
        #else
        return NSImage(cgImage: cgImage, size: NSSize(width: cgImage.width, height: cgImage.height))
        #endif
    }
}

struct PlatformImageView: View {
    let image: PlatformImage
    var interpolationNone = false

    @ViewBuilder
    var body: some View {
        #if os(iOS)
        if interpolationNone {
            Image(uiImage: image)
                .resizable()
                .interpolation(.none)
        } else {
            Image(uiImage: image)
                .resizable()
        }
        #else
        Image(nsImage: image)
            .resizable()
        #endif
    }
}

struct CoverImage: View {
    let drama: Drama
    var maxPixel: CGFloat = 1000
    @State private var image: PlatformImage?
    @State private var failed = false

    var body: some View {
        GeometryReader { proxy in
            ZStack {
                LinearGradient(
                    colors: [Palette.surfaceRaised, Color(hex: 0x0E0E10)],
                    startPoint: .topLeading,
                    endPoint: .bottomTrailing
                )
                if let image {
                    PlatformImageView(image: image)
                        .scaledToFill()
                        .frame(width: proxy.size.width, height: proxy.size.height)
                        .clipped()
                } else if failed {
                    Text(verbatim: String(drama.title.prefix(2)))
                        .font(.system(size: max(18, proxy.size.width * 0.22), weight: .black))
                        .foregroundStyle(Color.white.opacity(0.14))
                }
            }
        }
        .task(id: "\(drama.id)|\(drama.cover)") {
            if let cached = CoverStore.shared.cached(for: drama, maxPixel: maxPixel) {
                image = cached
                return
            }
            let loaded = await CoverStore.shared.image(for: drama, maxPixel: maxPixel)
            if Task.isCancelled { return }
            image = loaded
            failed = loaded == nil
        }
    }
}

struct PosterArtwork: View {
    let drama: Drama
    var progress: Double?
    var showsSource = true
    var compact = false

    var body: some View {
        ZStack(alignment: .bottomLeading) {
            CoverImage(drama: drama, maxPixel: compact ? 520 : 900)
            LinearGradient(
                stops: [
                    .init(color: .clear, location: 0.42),
                    .init(color: .black.opacity(0.72), location: 0.82),
                    .init(color: .black.opacity(0.92), location: 1),
                ],
                startPoint: .top,
                endPoint: .bottom
            )
            VStack(alignment: .leading, spacing: 5) {
                Text(drama.title)
                    .font(.system(size: compact ? 14 : 16, weight: .bold))
                    .foregroundStyle(Palette.textPrimary)
                    .lineLimit(2)
                    .multilineTextAlignment(.leading)
                HStack(spacing: 6) {
                    if showsSource {
                        Text(SourceName.short(drama.source))
                            .font(Typography.badge)
                            .foregroundStyle(Palette.amber)
                            .padding(.horizontal, 5)
                            .padding(.vertical, 1)
                            .background(Palette.amber.opacity(0.16), in: Capsule())
                    }
                    Text(drama.episodeLabel)
                        .font(Typography.badge)
                        .foregroundStyle(Palette.textSecondary)
                        .lineLimit(1)
                }
                if let progress, progress > 0 {
                    AmberProgressBar(progress: progress, height: 3)
                        .padding(.top, 2)
                }
            }
            .padding(compact ? 9 : 11)
        }
        .aspectRatio(2.0 / 3.0, contentMode: .fit)
        .clipShape(RoundedRectangle(cornerRadius: Metrics.posterRadius, style: .continuous))
    }
}
