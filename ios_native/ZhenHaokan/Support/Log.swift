import OSLog

enum AppLog {
    static let app = Logger(subsystem: "com.chenshengquan.zhenhaokan", category: "app")
    static let core = Logger(subsystem: "com.chenshengquan.zhenhaokan", category: "core")
    static let player = Logger(subsystem: "com.chenshengquan.zhenhaokan", category: "player")
    static let library = Logger(subsystem: "com.chenshengquan.zhenhaokan", category: "library")
    static let account = Logger(subsystem: "com.chenshengquan.zhenhaokan", category: "account")
}
