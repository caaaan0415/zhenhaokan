import SwiftUI

struct InlineTitleChrome: ViewModifier {
    func body(content: Content) -> some View {
        #if os(iOS)
        content.navigationBarTitleDisplayMode(.inline)
        #else
        content
        #endif
    }
}

extension View {
    func inlineTitleChrome() -> some View { modifier(InlineTitleChrome()) }
}
