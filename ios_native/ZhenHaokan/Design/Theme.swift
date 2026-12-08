import SwiftUI

enum Palette {
    static let background = Color(hex: 0x0B0B0D)
    static let surface = Color(hex: 0x151518)
    static let surfaceRaised = Color(hex: 0x1D1D21)
    static let amber = Color(hex: 0xF5A524)
    static let amberSoft = Color(hex: 0xF5A524).opacity(0.16)
    static let textPrimary = Color.white.opacity(0.94)
    static let textSecondary = Color.white.opacity(0.62)
    static let textTertiary = Color.white.opacity(0.40)
    static let separator = Color.white.opacity(0.10)
    static let scrim = Color.black.opacity(0.55)
}

extension Color {
    init(hex: UInt32, alpha: Double = 1) {
        self.init(
            .sRGB,
            red: Double((hex >> 16) & 0xFF) / 255,
            green: Double((hex >> 8) & 0xFF) / 255,
            blue: Double(hex & 0xFF) / 255,
            opacity: alpha
        )
    }
}

enum Metrics {
    static let pagePadding: CGFloat = 16
    static let gridGap: CGFloat = 12
    static let posterRadius: CGFloat = 12
    static let cardRadius: CGFloat = 16
    static let controlRadius: CGFloat = 22
}

enum Typography {
    static let hero = Font.system(size: 38, weight: .black, design: .default)
    static let title = Font.system(.title2, design: .default, weight: .bold)
    static let section = Font.system(.title3, design: .default, weight: .bold)
    static let body = Font.system(.subheadline, design: .default, weight: .regular)
    static let caption = Font.system(.caption, design: .default, weight: .medium)
    static let badge = Font.system(.caption2, design: .default, weight: .semibold)
}

struct AppBackground: View {
    var body: some View {
        ZStack {
            Palette.background
            RadialGradient(
                colors: [Palette.amber.opacity(0.06), .clear],
                center: .topLeading,
                startRadius: 0,
                endRadius: 520
            )
        }
        .ignoresSafeArea()
    }
}

extension View {
    func appPage() -> some View {
        background(AppBackground())
    }

    @ViewBuilder
    func hidden(_ condition: Bool) -> some View {
        if condition { self.hidden() } else { self }
    }
}
