import Foundation

enum SourceName {
    static func short(_ id: String) -> String {
        switch id {
        case "hongguo": return "红果"
        case "huangguo-video", "huangguoai", "cloudfront": return "黄果"
        case "dsd": return "帝果"
        case "huangdou": return "黄豆"
        case "huangju": return "剧果"
        case "beabox": return "笔盒"
        case "chaoliu": return "潮流AV"
        case "duanju-one": return "短剧one"
        case "hanime1": return "Hanime1"
        case "ikanbot": return "爱看机器人"
        case "missav": return "MissAV"
        case "sorani": return "青空"
        case "jinguoduanju": return "禁果短剧"
        default: return "站源"
        }
    }
}

enum SourceGroup: String, CaseIterable, Identifiable, Hashable {
    case hongguo
    case huangguo
    case dsd
    case huangju

    var id: String { rawValue }

    var title: String {
        switch self {
        case .hongguo: return "红果"
        case .huangguo: return "黄果"
        case .dsd: return "帝果"
        case .huangju: return "剧果"
        }
    }

    var sourceIDs: [String] {
        switch self {
        case .hongguo: return ["hongguo"]
        case .huangguo: return ["huangguo-video", "huangguoai", "cloudfront"]
        case .dsd: return ["dsd"]
        case .huangju: return ["huangju"]
        }
    }

    var primarySourceID: String {
        sourceIDs.first ?? "hongguo"
    }

    var supportsOnlineSearch: Bool {
        self != .huangguo
    }

    static func group(for sourceID: String) -> SourceGroup {
        for group in SourceGroup.allCases where group.sourceIDs.contains(sourceID) {
            return group
        }
        return .hongguo
    }
}

enum SourceChannel: String, CaseIterable, Identifiable, Hashable {
    case hongguo
    case huangguoVideo
    case huangguoAI
    case huangguoLegacy
    case dsd
    case huangju
    case beabox
    case chaoliu
    case duanjuOne
    case hanime1
    case ikanbot
    case missav
    case sorani
    case jinguoduanju

    var id: String { sourceID }

    var sourceID: String {
        switch self {
        case .hongguo: return "hongguo"
        case .huangguoVideo: return "huangguo-video"
        case .huangguoAI: return "huangguoai"
        case .huangguoLegacy: return "cloudfront"
        case .dsd: return "dsd"
        case .huangju: return "huangju"
        case .beabox: return "beabox"
        case .chaoliu: return "chaoliu"
        case .duanjuOne: return "duanju-one"
        case .hanime1: return "hanime1"
        case .ikanbot: return "ikanbot"
        case .missav: return "missav"
        case .sorani: return "sorani"
        case .jinguoduanju: return "jinguoduanju"
        }
    }

    var group: SourceGroup { SourceGroup.group(for: sourceID) }

    var title: String {
        switch self {
        case .hongguo: return "红果"
        case .huangguoVideo: return "黄果 · 视频"
        case .huangguoAI: return "黄果 · AI"
        case .huangguoLegacy: return "黄果 · 旧版"
        case .dsd: return "帝果"
        case .huangju: return "剧果"
        case .beabox: return "笔盒"
        case .chaoliu: return "潮流AV"
        case .duanjuOne: return "短剧one"
        case .hanime1: return "Hanime1"
        case .ikanbot: return "爱看机器人"
        case .missav: return "MissAV"
        case .sorani: return "青空"
        case .jinguoduanju: return "禁果短剧"
        }
    }

    var shortTitle: String {
        switch self {
        case .hongguo: return "红果"
        case .huangguoVideo: return "黄果视频"
        case .huangguoAI: return "黄果 AI"
        case .huangguoLegacy: return "黄果旧版"
        case .dsd: return "帝果"
        case .huangju: return "剧果"
        case .beabox: return "笔盒"
        case .chaoliu: return "潮流AV"
        case .duanjuOne: return "短剧one"
        case .hanime1: return "Hanime1"
        case .ikanbot: return "爱看机器人"
        case .missav: return "MissAV"
        case .sorani: return "青空"
        case .jinguoduanju: return "禁果短剧"
        }
    }

    var caption: String {
        switch self {
        case .hongguo: return "短剧 · 漫剧 · AI 剧"
        case .huangguoVideo: return "视频剧集"
        case .huangguoAI: return "AI 短剧"
        case .huangguoLegacy: return "旧版剧库"
        case .dsd: return "分类视频"
        case .huangju: return "热门 · 最新 · 分类短剧"
        case .beabox: return "分类视频 · 在线搜索"
        case .chaoliu: return "分类视频 · 在线搜索"
        case .duanjuOne: return "AI 短剧 · 分类 · 搜索"
        case .hanime1: return "分类视频 · 在线搜索"
        case .ikanbot: return "全网聚合搜索"
        case .missav: return "分类视频 · 在线搜索"
        case .sorani: return "番剧 · 剧场动画 · 特摄"
        case .jinguoduanju: return "推荐 · 分类短剧 · 在线搜索"
        }
    }

    var supportsOnlineSearch: Bool { group.supportsOnlineSearch }

    static func channel(for sourceID: String) -> SourceChannel? {
        allCases.first { $0.sourceID == sourceID }
    }
}

enum SourceCatalog {
    static func currentSourceID(for group: SourceGroup) -> String {
        group.primarySourceID
    }
}
