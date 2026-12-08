#if os(iOS)
import SwiftUI
import UIKit

struct TabBarLongPressBridge: UIViewRepresentable {
    let action: () -> Void

    func makeUIView(context: Context) -> TabBarProbeView {
        let view = TabBarProbeView()
        ChannelUnlockGesture.shared.action = action
        ChannelUnlockGesture.shared.install()
        return view
    }

    func updateUIView(_ uiView: TabBarProbeView, context: Context) {
        ChannelUnlockGesture.shared.action = action
        ChannelUnlockGesture.shared.install()
    }
}

final class TabBarProbeView: UIView {
    override func didMoveToWindow() {
        super.didMoveToWindow()
        ChannelUnlockGesture.shared.install()
    }
}

@MainActor
final class ChannelUnlockGesture: NSObject, UIGestureRecognizerDelegate {
    static let shared = ChannelUnlockGesture()

    var action: (() -> Void)?
    private weak var window: UIWindow?
    private var press: UILongPressGestureRecognizer?

    func install() {
        let target = UIApplication.shared.connectedScenes
            .compactMap { ($0 as? UIWindowScene)?.keyWindow }
            .first
        guard let target, target !== window else { return }
        if let press, let old = window {
            old.removeGestureRecognizer(press)
        }
        let recognizer = UILongPressGestureRecognizer(target: self, action: #selector(handle(_:)))
        recognizer.minimumPressDuration = 3
        recognizer.cancelsTouchesInView = false
        recognizer.delaysTouchesBegan = false
        recognizer.name = "channelUnlock"
        recognizer.delegate = self
        target.addGestureRecognizer(recognizer)
        press = recognizer
        window = target
    }

    func gestureRecognizer(
        _ gestureRecognizer: UIGestureRecognizer,
        shouldRecognizeSimultaneouslyWith other: UIGestureRecognizer
    ) -> Bool {
        true
    }

    @objc private func handle(_ gesture: UILongPressGestureRecognizer) {
        guard gesture.state == .began, let window else { return }
        let point = gesture.location(in: window)
        guard Self.isTabBarArea(point, window: window) else { return }
        action?()
    }

    private static func isTabBarArea(_ point: CGPoint, window: UIWindow) -> Bool {
        if let bar = findTabBar(in: window) {
            let frame = bar.convert(bar.bounds, to: window)
            if frame.contains(point) { return true }
        }
        var hit = window.hitTest(point, with: nil)
        while let view = hit, view !== window {
            if view is UITabBar { return true }
            hit = view.superview
        }
        if point.y >= window.bounds.height - 150 { return true }
        if point.x >= window.bounds.width - 150 { return true }
        return false
    }

    private static func findTabBar(in view: UIView) -> UITabBar? {
        if let bar = view as? UITabBar { return bar }
        for subview in view.subviews {
            if let found = findTabBar(in: subview) { return found }
        }
        return nil
    }
}
#endif
