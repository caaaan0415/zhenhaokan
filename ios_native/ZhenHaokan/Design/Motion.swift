import SwiftUI

enum Motion {
    static let quick = Animation.easeOut(duration: 0.18)
    static let soft = Animation.spring(response: 0.34, dampingFraction: 0.86)
    static let hero = Animation.spring(response: 0.5, dampingFraction: 0.9)
}

private struct ReduceMotionKey: EnvironmentKey {
    static let defaultValue = false
}

extension EnvironmentValues {
    var appReduceMotion: Bool {
        get { self[ReduceMotionKey.self] }
        set { self[ReduceMotionKey.self] = newValue }
    }
}
