import Foundation

enum PlayerDiagnostics {
    private static let queue = DispatchQueue(label: "com.chenshengquan.zhenhaokan.diagnostics")
    private static let maxBytes = 512 * 1024

    static var fileURL: URL {
        let base = FileManager.default.urls(for: .documentDirectory, in: .userDomainMask)[0]
        return base.appendingPathComponent("player.log")
    }

    static func log(_ message: String) {
        let line = "\(Self.timestamp()) \(message)\n"
        queue.async {
            guard let data = line.data(using: .utf8) else { return }
            let url = fileURL
            if let handle = try? FileHandle(forWritingTo: url) {
                defer { try? handle.close() }
                _ = try? handle.seekToEnd()
                try? handle.write(contentsOf: data)
                let size = (try? handle.offset()) ?? 0
                if size > UInt64(maxBytes) {
                    trim(url: url)
                }
            } else {
                try? data.write(to: url)
            }
        }
    }

    private static func trim(url: URL) {
        guard let data = try? Data(contentsOf: url), data.count > maxBytes / 2 else { return }
        let keep = data.suffix(maxBytes / 2)
        if let index = keep.firstIndex(of: 0x0A) {
            try? Data(keep[(index + 1)...]).write(to: url)
        }
    }

    private static func timestamp() -> String {
        let formatter = DateFormatter()
        formatter.dateFormat = "MM-dd HH:mm:ss.SSS"
        return formatter.string(from: Date())
    }
}
