#if os(iOS)
import ObjectiveC
import SwiftUI
import UIKit

@MainActor
final class StatusBarHider {
    static let shared = StatusBarHider()
    nonisolated(unsafe) static var forcedHidden = false
    private static var installed = false

    static func install() {
        guard !installed else { return }
        installed = true
        let original = NSSelectorFromString("prefersStatusBarHidden")
        let replacement = #selector(UIViewController.app_prefersStatusBarHidden)
        guard let originalMethod = class_getInstanceMethod(UIViewController.self, original),
              let replacementMethod = class_getInstanceMethod(UIViewController.self, replacement) else { return }
        method_exchangeImplementations(originalMethod, replacementMethod)
    }

    func setHidden(_ hidden: Bool) {
        Self.forcedHidden = hidden
        for scene in UIApplication.shared.connectedScenes.compactMap({ $0 as? UIWindowScene }) {
            var controller = scene.keyWindow?.rootViewController
            while let presented = controller?.presentedViewController {
                controller = presented
            }
            controller?.setNeedsStatusBarAppearanceUpdate()
            scene.keyWindow?.rootViewController?.setNeedsStatusBarAppearanceUpdate()
        }
    }
}

extension UIViewController {
    @objc func app_prefersStatusBarHidden() -> Bool {
        if StatusBarHider.forcedHidden { return true }
        return app_prefersStatusBarHidden()
    }
}
#endif
