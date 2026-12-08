#if os(iOS)
import UIKit

@MainActor
enum OrientationController {
    static func landscape() {
        request(.landscapeRight)
    }

    static func portrait() {
        request(.portrait)
    }

    private static func request(_ mask: UIInterfaceOrientationMask) {
        guard let scene = UIApplication.shared.connectedScenes
            .compactMap({ $0 as? UIWindowScene })
            .first else { return }
        scene.requestGeometryUpdate(.iOS(interfaceOrientations: mask)) { error in
            AppLog.player.debug("屏幕方向切换失败: \(error.localizedDescription, privacy: .public)")
        }
        scene.keyWindow?.rootViewController?.setNeedsUpdateOfSupportedInterfaceOrientations()
    }
}
#endif
