import Foundation

enum AppPaths {
    static var support: URL {
        FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0]
    }

    static var root: URL {
        support.appendingPathComponent("ZhenHaokan", isDirectory: true)
    }

    static var core: URL {
        root.appendingPathComponent("core", isDirectory: true)
    }

    static var library: URL {
        root.appendingPathComponent("library.json")
    }

    static func prepare() throws {
        for directory in [root, core] {
            try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
        }
    }
}
