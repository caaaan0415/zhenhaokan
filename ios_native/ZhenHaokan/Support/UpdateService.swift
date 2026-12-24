import Foundation
#if os(macOS)
import AppKit
import CryptoKit
#else
import UIKit
#endif

@MainActor
@Observable
final class UpdateService {
    static let shared = UpdateService()

    enum State: Equatable {
        case idle
        case checking
        case downloading(Double)
        case upToDate
        case failed(String)
    }

    private(set) var state: State = .idle
    var availableVersion = ""
    var availableNotes = ""

    private static let manifestDefaults: [String] = {
        #if os(macOS)
        return [
            "https://us.csqapp.xyz/zhenhaokan/native-mac.json",
            "https://github.com/caaaan0415/guoapp/releases/latest/download/native-mac.json",
        ]
        #else
        return []
        #endif
    }()

    private var manifestURLs: [String] {
        if let override = UserDefaults.standard.string(forKey: "updateManifestURL"), Self.acceptable(override) {
            return [override]
        }
        if let override = ProcessInfo.processInfo.environment["ZHENHAOKAN_UPDATE_MANIFEST"],
           Self.acceptable(override) {
            return [override]
        }
        return Self.manifestDefaults
    }

    private static func acceptable(_ address: String) -> Bool {
        guard let url = URL(string: address), let host = url.host else { return false }
        if url.scheme == "https" { return true }
        return url.scheme == "http" && (host == "127.0.0.1" || host == "localhost")
    }

    private var localBuild: Int {
        Int(Bundle.main.infoDictionary?["CFBundleVersion"] as? String ?? "") ?? 0
    }

    private var targetAppPath: String {
        let bundle = Bundle.main.bundleURL
        if bundle.path.hasPrefix("/Applications/") { return bundle.path }
        return "/Applications/\(bundle.lastPathComponent)"
    }

    private var diagnostics: Bool { UserDefaults.standard.bool(forKey: "updateDiagnostics") }

    private static var logURL: URL {
        FileManager.default.urls(for: .documentDirectory, in: .userDomainMask)[0]
            .appendingPathComponent("update.log")
    }

    private func log(_ message: String) {
        let line = "\(Date()) \(message)\n"
        guard let data = line.data(using: .utf8) else { return }
        let url = Self.logURL
        if let handle = try? FileHandle(forWritingTo: url) {
            defer { try? handle.close() }
            _ = try? handle.seekToEnd()
            try? handle.write(contentsOf: data)
        } else {
            try? data.write(to: url)
        }
    }

    func checkAutomatically() {
        #if os(iOS)
        return
        #else
        guard state == .idle || state == .upToDate else { return }
        if diagnostics {
            Task { await runDiagnostics() }
            return
        }
        Task {
            if let offer = await fetchOffer(silent: true) {
                await present(offer, automatic: true)
            }
        }
        #endif
    }

    #if os(macOS)
    private func runDiagnostics() async {
        log("diagnostics start local=\(localBuild) target=\(targetAppPath) manifests=\(manifestURLs.joined(separator: ","))")
        guard let offer = await fetchOffer(silent: true) else {
            log("diagnostics no offer")
            return
        }
        log("diagnostics offer version=\(offer.version) forced=\(offer.forced) url=\(offer.url) sha256=\(offer.sha256)")
        do {
            try await downloadAndInstall(offer)
            log("diagnostics install launched")
        } catch {
            log("diagnostics failed \(error.localizedDescription)")
        }
    }
    #endif

    func checkManually() {
        #if os(iOS)
        return
        #else
        guard state == .idle || state == .upToDate else { return }
        Task {
            let offer = await fetchOffer(silent: false)
            if let offer {
                await present(offer, automatic: false)
            } else if case .idle = state {
                state = .upToDate
            }
        }
        #endif
    }

    private struct Offer {
        var version: String
        var notes: String
        var url: String
        var sha256: String
        var forced: Bool
    }

    private func fetchOffer(silent: Bool) async -> Offer? {
        state = .checking
        defer { if case .checking = state { state = .idle } }
        var lastError: String?
        for address in manifestURLs {
            do {
                let offer = try await fetch(address: address)
                availableVersion = offer?.version ?? ""
                availableNotes = offer?.notes ?? ""
                if offer == nil, !silent {
                    #if os(macOS)
                    notify("已是最新版本", "当前构建 \(localBuild) 已是最新。")
                    #endif
                }
                return offer
            } catch {
                lastError = error.localizedDescription
            }
        }
        if !silent, !diagnostics {
            let message = lastError ?? "暂时无法检查更新"
            #if os(macOS)
            notify("检查更新失败", message)
            #else
            state = .failed(message)
            #endif
        }
        log("diagnostics fetch failed \(lastError ?? "")")
        return nil
    }

    private func fetch(address: String) async throws -> Offer? {
        guard let url = URL(string: address) else { throw UpdateFailure("更新地址无效") }
        var request = URLRequest(url: url)
        request.timeoutInterval = 20
        request.setValue("zhenhaokan", forHTTPHeaderField: "User-Agent")
        let (data, response) = try await URLSession.shared.data(for: request)
        guard let http = response as? HTTPURLResponse, http.statusCode == 200 else {
            throw UpdateFailure("暂时无法检查更新")
        }
        guard let object = try JSONSerialization.jsonObject(with: data) as? [String: Any],
              let remoteBuild = intValue(object["build"]),
              let downloadURL = Self.platformURL(of: object),
              Self.acceptable(downloadURL),
              let digest = Self.platformDigest(of: object),
              digest.count == 64 else {
            throw UpdateFailure("更新清单无法读取")
        }
        guard remoteBuild > localBuild else { return nil }
        let minBuild = intValue(object["min_build"]) ?? 0
        let version = (object["version"] as? String).flatMap { $0.isEmpty ? nil : $0 } ?? "\(remoteBuild)"
        let notes = (object["notes"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        return Offer(version: version, notes: notes, url: downloadURL,
                     sha256: digest.lowercased(), forced: minBuild > localBuild)
    }

    private static func platformPayload(of object: [String: Any]) -> [String: Any]? {
        #if os(iOS)
        return object["ios"] as? [String: Any]
        #else
        return object["macos"] as? [String: Any]
        #endif
    }

    private static func platformURL(of object: [String: Any]) -> String? {
        platformPayload(of: object)?["url"] as? String
    }

    private static func platformDigest(of object: [String: Any]) -> String? {
        platformPayload(of: object)?["sha256"] as? String
    }

    #if os(macOS)
    private func present(_ offer: Offer, automatic: Bool) async {
        if diagnostics {
            do {
                try await downloadAndInstall(offer)
            } catch {
                log("diagnostics failed \(error.localizedDescription)")
            }
            return
        }
        let alert = NSAlert()
        alert.messageText = offer.forced ? "需要更新后才能继续" : "发现新版本 \(offer.version)"
        alert.informativeText = offer.notes.isEmpty ? "点更新后会下载并重新打开。" : offer.notes
        alert.addButton(withTitle: "更新")
        if !offer.forced {
            alert.addButton(withTitle: "稍后")
        }
        let accepted = alert.runModal() == .alertFirstButtonReturn
        guard accepted else { return }
        do {
            try await downloadAndInstall(offer)
        } catch {
            state = .failed(error.localizedDescription)
            notify("更新失败", error.localizedDescription)
        }
    }
    #endif

    #if os(macOS)
    private func downloadAndInstall(_ offer: Offer) async throws {
        guard let url = URL(string: offer.url) else { throw UpdateFailure("更新地址无效") }
        let panel = ProgressPanel(title: "正在下载更新 \(offer.version)")
        panel.show()
        defer { panel.close() }
        var lastError: Error?
        var file: URL?
        for _ in 0..<2 {
            do {
                file = try await UpdateDownloader.shared.download(url) { [weak self] progress in
                    guard let self else { return }
                    Task { @MainActor in
                        self.state = .downloading(progress)
                        panel.update(progress)
                    }
                }
                break
            } catch {
                lastError = error
                log("download attempt failed, retrying: \(error.localizedDescription)")
            }
        }
        guard let file else { throw lastError ?? UpdateFailure("下载失败") }
        state = .downloading(1)
        log("download finished bytes=\((try? FileManager.default.attributesOfItem(atPath: file.path)[.size] as? Int) ?? -1)")
        let digest = try sha256(of: file)
        guard digest == offer.sha256 else {
            try? FileManager.default.removeItem(at: file)
            throw UpdateFailure("安装包校验失败")
        }
        log("sha256 verified, launching helper")
        try launchHelper(dmg: file)
    }

    private func sha256(of file: URL) throws -> String {
        let handle = try FileHandle(forReadingFrom: file)
        defer { try? handle.close() }
        var hasher = SHA256()
        while let chunk = try handle.read(upToCount: 1 << 20), !chunk.isEmpty {
            hasher.update(data: chunk)
        }
        return hasher.finalize().map { String(format: "%02x", $0) }.joined()
    }

    private func launchHelper(dmg: URL) throws {
        guard let executable = Bundle.main.url(forResource: "ZhenHaokanUpdater", withExtension: nil) else {
            throw UpdateFailure("更新程序缺失")
        }
        let staged = try stageHelper(from: executable)
        signAdHoc(staged)
        let ready = URL(fileURLWithPath: "/tmp/zhenhaokan-updater.ready")
        try? FileManager.default.removeItem(at: ready)
        let opened = runAndWait("/usr/bin/open", [
            "-n", "-a", staged.path, "--args",
            "--pid", "\(ProcessInfo.processInfo.processIdentifier)",
            "--dmg", dmg.path,
            "--target", targetAppPath,
        ])
        guard opened == 0 else { throw UpdateFailure("无法启动更新程序") }
        // 等助手就绪再退出：立刻退会把刚拉起的助手一起带走，更新就卡在旧版本上循环提醒。
        let deadline = Date().addingTimeInterval(6)
        while Date() < deadline, !FileManager.default.fileExists(atPath: ready.path) {
            usleep(100_000)
        }
        log("helper ready=\(FileManager.default.fileExists(atPath: ready.path)) terminating pid=\(ProcessInfo.processInfo.processIdentifier)")
        NSApp.terminate(nil)
        // terminate 会被窗口或模态吃掉：3 秒后还活着就 stop 硬退，别让更新卡在旧实例上。
        DispatchQueue.main.asyncAfter(deadline: .now() + 3) { [weak self] in
            guard let self else { return }
            self.log("terminate fallback stop")
            NSApp.stop(nil)
        }
    }

    private func stageHelper(from executable: URL) throws -> URL {
        let bundle = FileManager.default.temporaryDirectory
            .appendingPathComponent("ZhenHaokanUpdater-\(UUID().uuidString).app")
        let macOS = bundle.appendingPathComponent("Contents/MacOS")
        let contents = bundle.appendingPathComponent("Contents")
        try FileManager.default.createDirectory(at: macOS, withIntermediateDirectories: true)
        let binary = macOS.appendingPathComponent("ZhenHaokanUpdater")
        try FileManager.default.copyItem(at: executable, to: binary)
        try FileManager.default.setAttributes([.posixPermissions: 0o755], ofItemAtPath: binary.path)
        let info: [String: Any] = [
            "CFBundleExecutable": "ZhenHaokanUpdater",
            "CFBundleIdentifier": "com.chenshengquan.zhenhaokan.mac.updater",
            "CFBundleName": "真好看更新",
            "CFBundlePackageType": "APPL",
            "CFBundleShortVersionString": "1.0",
            "CFBundleVersion": "1",
            "LSUIElement": true,
            "LSMinimumSystemVersion": "15.0",
        ]
        let data = try PropertyListSerialization.data(fromPropertyList: info, format: .xml, options: 0)
        try data.write(to: contents.appendingPathComponent("Info.plist"))
        try "APPL????".data(using: .ascii)?.write(to: contents.appendingPathComponent("PkgInfo"))
        return bundle
    }

    // 改写 Info.plist 会让拷贝出来的助手签名失效（AMFI 报 no CMS blob），先就地 ad-hoc 重签。
    private func signAdHoc(_ bundle: URL) {
        _ = runAndWait("/usr/bin/codesign", ["--force", "--sign", "-", "--timestamp=none", bundle.path])
    }

    private func runAndWait(_ tool: String, _ arguments: [String]) -> Int32 {
        let process = Process()
        process.executableURL = URL(fileURLWithPath: tool)
        process.arguments = arguments
        process.standardOutput = FileHandle.nullDevice
        process.standardError = FileHandle.nullDevice
        do {
            try process.run()
        } catch {
            return -1
        }
        process.waitUntilExit()
        return process.terminationStatus
    }

    private func notify(_ title: String, _ message: String) {
        let alert = NSAlert()
        alert.messageText = title
        alert.informativeText = message
        alert.addButton(withTitle: "好")
        alert.runModal()
    }

    #endif

    private func intValue(_ value: Any?) -> Int? {
        if let number = value as? Int { return number }
        if let number = value as? NSNumber { return number.intValue }
        if let text = value as? String { return Int(text.trimmingCharacters(in: .whitespaces)) }
        return nil
    }

}

struct UpdateFailure: LocalizedError {
    let message: String

    init(_ message: String) { self.message = message }
    var errorDescription: String? { message }
}

#if os(macOS)
private final class UpdateDownloader: NSObject, URLSessionDownloadDelegate {
    static let shared = UpdateDownloader()

    private var session: URLSession?
    private var continuation: CheckedContinuation<URL, Error>?
    private var progressHandler: ((Double) -> Void)?
    private var destination: URL?
    private var stallTask: Task<Void, Never>?
    private var lastProgress = Date()

    func download(_ url: URL, progress: @escaping (Double) -> Void) async throws -> URL {
        try await withCheckedThrowingContinuation { continuation in
            self.continuation = continuation
            self.progressHandler = progress
            self.lastProgress = Date()
            self.startStallWatch()
            let configuration = URLSessionConfiguration.ephemeral
            configuration.timeoutIntervalForRequest = 60
            let delegateQueue = OperationQueue()
            delegateQueue.maxConcurrentOperationCount = 1
            let session = URLSession(configuration: configuration, delegate: self, delegateQueue: delegateQueue)
            self.session = session
            var request = URLRequest(url: url)
            request.setValue("zhenhaokan", forHTTPHeaderField: "User-Agent")
            session.downloadTask(with: request).resume()
        }
    }

    private func startStallWatch() {
        stallTask?.cancel()
        stallTask = Task { [weak self] in
            while !Task.isCancelled {
                try? await Task.sleep(nanoseconds: 5_000_000_000)
                guard let self, !Task.isCancelled else { return }
                if Date().timeIntervalSince(self.lastProgress) > 45 {
                    self.finish(.failure(UpdateFailure("下载停滞")))
                    return
                }
            }
        }
    }

    func urlSession(_ session: URLSession, downloadTask: URLSessionDownloadTask,
                    didWriteData bytesWritten: Int64, totalBytesWritten: Int64,
                    totalBytesExpectedToWrite: Int64) {
        guard totalBytesExpectedToWrite > 0 else { return }
        lastProgress = Date()
        progressHandler?(Double(totalBytesWritten) / Double(totalBytesExpectedToWrite))
    }

    func urlSession(_ session: URLSession, downloadTask: URLSessionDownloadTask,
                    didFinishDownloadingTo location: URL) {
        let status = (downloadTask.response as? HTTPURLResponse)?.statusCode ?? 0
        guard status == 200 else {
            finish(.failure(UpdateFailure("下载失败")))
            return
        }
        let target = FileManager.default.temporaryDirectory
            .appendingPathComponent("zhenhaokan-update-\(UUID().uuidString).dmg")
        do {
            try? FileManager.default.removeItem(at: target)
            try FileManager.default.moveItem(at: location, to: target)
            finish(.success(target))
        } catch {
            finish(.failure(error))
        }
    }

    func urlSession(_ session: URLSession, task: URLSessionTask, didCompleteWithError error: Error?) {
        guard let error else { return }
        finish(.failure(error))
    }

    private func finish(_ result: Result<URL, Error>) {
        stallTask?.cancel()
        stallTask = nil
        session?.invalidateAndCancel()
        session = nil
        progressHandler = nil
        let continuation = self.continuation
        self.continuation = nil
        continuation?.resume(with: result)
    }
}

@MainActor
private final class ProgressPanel {
    private var window: NSWindow?
    private let label = NSTextField(labelWithString: "")
    private let bar = NSProgressIndicator()

    init(title: String) {
        let window = NSWindow(
            contentRect: NSRect(x: 0, y: 0, width: 380, height: 110),
            styleMask: [.titled],
            backing: .buffered,
            defer: false
        )
        window.title = title
        window.isReleasedWhenClosed = false
        let content = NSView(frame: window.contentRect(forFrameRect: window.frame))
        label.frame = NSRect(x: 24, y: 62, width: 332, height: 20)
        label.stringValue = "准备中…"
        bar.frame = NSRect(x: 24, y: 34, width: 332, height: 16)
        bar.isIndeterminate = true
        bar.style = .bar
        bar.startAnimation(nil)
        content.addSubview(label)
        content.addSubview(bar)
        window.contentView = content
        window.center()
        self.window = window
    }

    func show() {
        window?.makeKeyAndOrderFront(nil)
    }

    func update(_ progress: Double) {
        bar.isIndeterminate = false
        bar.doubleValue = progress * 100
        label.stringValue = "\(Int((progress * 100).rounded()))%"
    }

    func close() {
        window?.orderOut(nil)
        window = nil
    }
}
#endif
