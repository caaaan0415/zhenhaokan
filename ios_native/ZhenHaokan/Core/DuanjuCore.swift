import Foundation

final class CoreClient: @unchecked Sendable {
    static let shared = CoreClient()

    private let queue = DispatchQueue(
        label: "com.chenshengquan.zhenhaokan.core",
        qos: .userInitiated,
        attributes: .concurrent
    )

    private final class Reply: @unchecked Sendable {
        private let lock = NSLock()
        private var settled = false
        private let continuation: CheckedContinuation<JSONValue, Error>

        init(_ continuation: CheckedContinuation<JSONValue, Error>) {
            self.continuation = continuation
        }

        func settle(_ result: Result<JSONValue, Error>) {
            lock.lock()
            let ready = !settled
            settled = true
            lock.unlock()
            guard ready else { return }
            continuation.resume(with: result)
        }
    }

    func request(
        _ body: [String: JSONValue],
        timeout: TimeInterval = 70,
        cancelOnTimeout: Bool = false
    ) async throws -> JSONValue {
        guard let payload = try? JSONValue.object(body).data() else {
            throw CoreFailure("请求格式无效")
        }
        return try await withCheckedThrowingContinuation { continuation in
            let reply = Reply(continuation)
            queue.async {
                reply.settle(Self.perform(payload))
            }
            Task.detached(priority: .utility) { [weak self] in
                try? await Task.sleep(nanoseconds: UInt64(max(timeout, 0.1) * 1_000_000_000))
                reply.settle(.failure(CoreFailure("站源响应超时，请重试", code: "timeout")))
                guard cancelOnTimeout else { return }
                self?.cancelRead(body)
            }
        }
    }

    private func cancelRead(_ body: [String: JSONValue]) {
        let cancelable: Set<String> = [
            "catalog", "categories", "suggestions", "recommendations",
            "metadata", "danmaku", "preload", "prepareHandoff",
        ]
        guard let action = body["action"]?.string, cancelable.contains(action),
              let session = body["session"]?.string, !session.isEmpty,
              let sequence = body["sequence"]?.int else { return }
        queue.async {
            guard let payload = try? JSONValue.object([
                "action": .string("cancelRead"),
                "session": .string(session),
                "sequence": .int(sequence),
            ]).data() else { return }
            _ = Self.perform(payload)
        }
    }

    private static func perform(_ payload: Data) -> Result<JSONValue, Error> {
        guard let text = String(data: payload, encoding: .utf8) else {
            return .failure(CoreFailure("请求格式无效"))
        }
        guard let input = strdup(text) else {
            return .failure(CoreFailure("本地核心处理失败，请重试"))
        }
        defer { free(input) }
        guard let output = DuanjuRequest(input) else {
            return .failure(CoreFailure("本地核心没有返回结果"))
        }
        defer { DuanjuFree(output) }
        let reply = String(cString: output)
        guard let data = reply.data(using: .utf8),
              let envelope = try? JSONValue.from(response: data) else {
            return .failure(CoreFailure("本地核心返回格式无效"))
        }
        guard envelope["ok"]?.bool == true else {
            return .failure(CoreFailure(
                envelope["error"]?.string ?? "读取失败，请重试",
                code: envelope["code"]?.string ?? ""
            ))
        }
        return .success(envelope["data"] ?? .object([:]))
    }
}
