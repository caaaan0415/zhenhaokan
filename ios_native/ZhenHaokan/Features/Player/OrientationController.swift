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
        // 旋转动画结束后内容树可能停在旧尺寸上，补两次强制重排。
        for delay in [0.05, 0.4] {
            DispatchQueue.main.asyncAfter(deadline: .now() + delay) {
                scene.keyWindow?.setNeedsLayout()
                scene.keyWindow?.layoutIfNeeded()
            }
        }
    }
}
#endif
