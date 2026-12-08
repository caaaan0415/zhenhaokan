import Foundation

enum SourceSelectionState {
    case current
    case available
    case unavailable(String)
}

struct SourceSelection: Identifiable {
    let group: SourceGroup
    let state: SourceSelectionState
    let sourceID: String

    var id: String { group.rawValue }

    var enabled: Bool {
        if case .unavailable = state { return false }
        return true
    }

    var isCurrent: Bool {
        if case .current = state { return true }
        return false
    }

    var title: String {
        switch state {
        case .current: return "\(group.title) · 当前"
        case .available: return group.title
        case .unavailable(let reason): return "\(group.title) · \(reason)"
        }
    }
}

enum TitleMatcher {
    static func normalize(_ value: String) -> String {
        var text = value.applyingTransform(.fullwidthToHalfwidth, reverse: false) ?? value
        text = text.lowercased()
        let suffixes = ["第一季", "第二季", "第三季", "第四季", "合集", "全集", "完整版"]
        for suffix in suffixes {
            if text.hasSuffix(suffix) {
                text = String(text.dropLast(suffix.count))
            }
        }
        return String(text.filter { character in
            character.isLetter || character.isNumber
        })
    }

    static func matches(_ left: String, _ right: String) -> Bool {
        let a = normalize(left)
        let b = normalize(right)
        guard a.count >= 2, b.count >= 2 else { return false }
        if a == b { return true }
        if a.count >= 4, b.contains(a), abs(a.count - b.count) <= 2 { return true }
        if b.count >= 4, a.contains(b), abs(a.count - b.count) <= 2 { return true }
        return false
    }

    static func best(in items: [Drama], title: String) -> Drama? {
        let target = normalize(title)
        if let exact = items.first(where: { normalize($0.title) == target }) { return exact }
        return items
            .filter { matches($0.title, title) }
            .min { abs(normalize($0.title).count - target.count) < abs(normalize($1.title).count - target.count) }
    }
}

@MainActor
enum SourceSwitcher {
    static func selections(for drama: Drama, app: AppModel) -> [SourceSelection] {
        guard let currentGroup = SourceGroup.allCases.first(where: { $0.sourceIDs.contains(drama.source) }) else {
            return []
        }
        let groups = app.channelsUnlocked ? SourceGroup.allCases : [currentGroup]
        return groups.map { group in
            if group == currentGroup {
                return SourceSelection(group: group, state: .current, sourceID: drama.source)
            }
            if group.supportsOnlineSearch {
                if let known = app.knownMatch(for: drama, group: group) {
                    switch known {
                    case .found(let match):
                        return SourceSelection(group: group, state: .available, sourceID: match.source)
                    case .none:
                        return SourceSelection(group: group, state: .unavailable("未找到"), sourceID: group.primarySourceID)
                    }
                }
                return SourceSelection(group: group, state: .available, sourceID: group.primarySourceID)
            }
            if let cached = cachedMatch(for: drama, in: group, app: app) {
                return SourceSelection(group: group, state: .available, sourceID: cached.source)
            }
            return SourceSelection(group: group, state: .unavailable("暂不可用"), sourceID: group.primarySourceID)
        }
    }

    static func cachedMatch(for drama: Drama, in group: SourceGroup, app: AppModel) -> Drama? {
        for source in group.sourceIDs {
            if let items = app.cachedHuangguo[source], let match = TitleMatcher.best(in: items, title: drama.title) {
                return match
            }
        }
        return nil
    }

    static func find(_ drama: Drama, in group: SourceGroup, app: AppModel) async throws -> Drama {
        if group.sourceIDs.contains(drama.source) { return drama }
        if !group.supportsOnlineSearch {
            if let cached = cachedMatch(for: drama, in: group, app: app) { return cached }
            throw CoreFailure("\(group.title)暂不可用")
        }
        for source in group.sourceIDs {
            guard let page = try? await app.api.catalog(source: source, query: drama.title),
                  let match = TitleMatcher.best(in: page.items, title: drama.title) else { continue }
            app.sourceMatches[drama.id, default: [:]][group] = .found(match)
            return match
        }
        app.sourceMatches[drama.id, default: [:]][group] = .none
        throw CoreFailure("\(group.title)未找到《\(drama.title)》")
    }

    static func open(
        drama: Drama,
        group: SourceGroup,
        app: AppModel,
        episode: Int?,
        position: Double?
    ) async {
        if group.sourceIDs.contains(drama.source) {
            app.play(drama, episode: episode, position: position)
            return
        }
        app.busy = "正在切换到\(group.title)"
        defer { app.busy = nil }
        do {
            let match = try await find(drama, in: group, app: app)
            app.toast.show("已切换到\(group.title)", style: .success)
            app.play(match, episode: episode, position: position)
        } catch {
            app.toast.show(error.localizedDescription, style: .error)
        }
    }
}
