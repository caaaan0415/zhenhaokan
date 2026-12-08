import CryptoKit
import Foundation

enum FFmpegDecoder {
    private static let queue = DispatchQueue(label: "com.chenshengquan.zhenhaokan.ffmpeg", qos: .userInitiated)

    private static var cacheDirectory: URL {
        FileManager.default.urls(for: .cachesDirectory, in: .userDomainMask)[0]
            .appendingPathComponent("clear-media", isDirectory: true)
    }

    static func clearMedia(for plan: PlaybackPlan) async throws -> URL {
        guard let source = plan.mediaURL else {
            throw CoreFailure("没有取到播放地址")
        }
        guard !plan.decryptionKey.isEmpty else { return source }
        let digest = SHA256.hash(data: Data((plan.url + "|" + plan.decryptionKey).utf8))
            .map { String(format: "%02x", $0) }
            .joined()
        try FileManager.default.createDirectory(at: cacheDirectory, withIntermediateDirectories: true)
        let output = cacheDirectory.appendingPathComponent(digest + ".mp4")
        if let attributes = try? FileManager.default.attributesOfItem(atPath: output.path),
           let size = attributes[.size] as? Int, size > 0 {
            return output
        }
        let partial = cacheDirectory.appendingPathComponent(digest + ".part.mp4")
        try? FileManager.default.removeItem(at: partial)
        let arguments = [
            "-hide_banner",
            "-loglevel", "error",
            "-decryption_key", plan.decryptionKey,
            "-i", plan.url,
            "-map", "0:v:0?",
            "-map", "0:a:0?",
            "-c", "copy",
            "-movflags", "+faststart",
            "-y", partial.path,
        ]
        let succeeded = await run(arguments)
        guard succeeded, FileManager.default.fileExists(atPath: partial.path) else {
            try? FileManager.default.removeItem(at: partial)
            throw CoreFailure("视频解密失败，请重试或切换片源")
        }
        try? FileManager.default.removeItem(at: output)
        try FileManager.default.moveItem(at: partial, to: output)
        prune()
        return output
    }

    private static func run(_ arguments: [String]) async -> Bool {
        await withCheckedContinuation { continuation in
            queue.async {
                let session = FFmpegKit.execute(withArguments: arguments)
                let succeeded = session?.getReturnCode()?.isValueSuccess() ?? false
                if !succeeded {
                    AppLog.player.debug("ffmpeg 解密失败")
                }
                continuation.resume(returning: succeeded)
            }
        }
    }

    private static func prune() {
        guard let files = try? FileManager.default.contentsOfDirectory(
            at: cacheDirectory,
            includingPropertiesForKeys: [.contentModificationDateKey],
            options: [.skipsHiddenFiles]
        ) else { return }
        let sorted = files.sorted { left, right in
            let leftDate = (try? left.resourceValues(forKeys: [.contentModificationDateKey]).contentModificationDate) ?? .distantPast
            let rightDate = (try? right.resourceValues(forKeys: [.contentModificationDateKey]).contentModificationDate) ?? .distantPast
            return leftDate > rightDate
        }
        for file in sorted.dropFirst(6) {
            try? FileManager.default.removeItem(at: file)
        }
    }
}
