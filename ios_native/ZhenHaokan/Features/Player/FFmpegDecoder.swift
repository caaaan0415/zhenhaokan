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
        try await decrypt(source: plan.url, key: plan.decryptionKey, to: output)
        prune()
        return output
    }

    static func decrypt(source: String, key: String, to output: URL) async throws {
        let partial = output.deletingPathExtension().appendingPathExtension("part.mp4")
        try? FileManager.default.removeItem(at: partial)
        let arguments = [
            "-hide_banner",
            "-loglevel", "error",
            "-decryption_key", key,
            "-i", source,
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
    }

    private struct DownloadIndexEntry: Decodable {
        var id: String = ""
        var state: String = ""
        var key: String = ""
        var file: String = ""
        var folder: String = ""

        private enum CodingKeys: String, CodingKey {
            case id, state, key, file, folder
        }

        init(from decoder: any Decoder) throws {
            let container = try decoder.container(keyedBy: CodingKeys.self)
            id = try container.decodeIfPresent(String.self, forKey: .id) ?? ""
            state = try container.decodeIfPresent(String.self, forKey: .state) ?? ""
            key = try container.decodeIfPresent(String.self, forKey: .key) ?? ""
            file = try container.decodeIfPresent(String.self, forKey: .file) ?? ""
            folder = try container.decodeIfPresent(String.self, forKey: .folder) ?? ""
        }
    }

    private struct DownloadLocationFile: Decodable {
        var directory: String = ""

        private enum CodingKeys: String, CodingKey {
            case directory
        }

        init(from decoder: any Decoder) throws {
            let container = try decoder.container(keyedBy: CodingKeys.self)
            directory = try container.decodeIfPresent(String.self, forKey: .directory) ?? ""
        }
    }

    @MainActor private static var decryptingCompleted = false

    /// 下载列表落盘的是红果原始 CENC 加密流；启动和进下载页时把已完成的
    /// 加密文件补解密成普通 mp4，App 外的播放器也能直接播。
    @MainActor
    static func decryptCompletedDownloads() async {
        guard !decryptingCompleted else { return }
        decryptingCompleted = true
        defer { decryptingCompleted = false }
        let root = downloadRoot()
        guard let data = try? Data(contentsOf: root.appendingPathComponent("index.json")),
              let entries = try? JSONDecoder().decode([DownloadIndexEntry].self, from: data) else { return }
        for entry in entries {
            guard entry.state == "completed", !entry.key.isEmpty, !entry.id.isEmpty else { continue }
            let directory = entry.folder.isEmpty
                ? root.appendingPathComponent(entry.id)
                : URL(fileURLWithPath: entry.folder)
            let media = directory.appendingPathComponent(entry.file.isEmpty ? "media.mp4" : entry.file)
            guard FileManager.default.fileExists(atPath: media.path), isEncrypted(media) else { continue }
            try? await decrypt(source: media.path, key: entry.key, to: media)
        }
    }

    private static func downloadRoot() -> URL {
        let core = AppPaths.core
        if let data = try? Data(contentsOf: core.appendingPathComponent("download-location.json")),
           let value = try? JSONDecoder().decode(DownloadLocationFile.self, from: data),
           !value.directory.isEmpty, FileManager.default.fileExists(atPath: value.directory) {
            return URL(fileURLWithPath: value.directory)
        }
        return core.appendingPathComponent("downloads")
    }

    private static func isEncrypted(_ url: URL) -> Bool {
        guard let handle = try? FileHandle(forReadingFrom: url) else { return false }
        defer { try? handle.close() }
        let chunk = (try? handle.read(upToCount: 524288)) ?? Data()
        return String(data: chunk, encoding: .isoLatin1)?.contains("encv") ?? false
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
