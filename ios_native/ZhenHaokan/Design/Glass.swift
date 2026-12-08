import SwiftUI

private struct GlassEnabledKey: EnvironmentKey {
    static let defaultValue = true
}

extension EnvironmentValues {
    var appGlassEnabled: Bool {
        get { self[GlassEnabledKey.self] }
        set { self[GlassEnabledKey.self] = newValue }
    }
}

struct GlassSurface<Content: View>: View {
    var cornerRadius: CGFloat = Metrics.controlRadius
    var tint: Color?
    var interactive = false
    var padding: EdgeInsets = EdgeInsets()
    @Environment(\.appGlassEnabled) private var glassEnabled
    @Environment(\.accessibilityReduceTransparency) private var reduceTransparency
    @ViewBuilder var content: Content

    var body: some View {
        let shape = RoundedRectangle(cornerRadius: cornerRadius, style: .continuous)
        Group {
            if glassEnabled && !reduceTransparency {
                content
                    .padding(padding)
                    .glassEffect(
                        tint.map { Glass.regular.tint($0).interactive(interactive) }
                            ?? (interactive ? Glass.regular.interactive() : Glass.regular),
                        in: shape
                    )
            } else {
                content
                    .padding(padding)
                    .background(
                        reduceTransparency ? AnyShapeStyle(Palette.surfaceRaised) : AnyShapeStyle(.regularMaterial),
                        in: shape
                    )
                    .overlay(shape.strokeBorder(Palette.separator, lineWidth: 0.6))
            }
        }
    }
}

struct GlassCircleButton: View {
    let systemImage: String
    var label: String?
    var selected = false
    var size: CGFloat = 44
    var action: () -> Void
    @Environment(\.accessibilityReduceTransparency) private var reduceTransparency

    var body: some View {
        Button(action: action) {
            VStack(spacing: 4) {
                Image(systemName: systemImage)
                    .font(.system(size: 19, weight: .semibold))
                    .foregroundStyle(selected ? Palette.amber : Palette.textPrimary)
                    .frame(width: size, height: size)
                    .background {
                        if reduceTransparency {
                            Circle().fill(Palette.surfaceRaised)
                        } else {
                            Circle().fill(.ultraThinMaterial)
                        }
                    }
                    .overlay(Circle().strokeBorder(Color.white.opacity(0.14), lineWidth: 0.6))
                if let label {
                    Text(label)
                        .font(Typography.badge)
                        .foregroundStyle(Palette.textSecondary)
                }
            }
        }
        .buttonStyle(.plain)
        .accessibilityLabel(label ?? systemImage)
    }
}

struct GlassCapsuleButton: View {
    let title: String
    var systemImage: String?
    var prominent = false
    var action: () -> Void

    var body: some View {
        Button(action: action) {
            HStack(spacing: 7) {
                if let systemImage {
                    Image(systemName: systemImage).font(.system(size: 15, weight: .bold))
                }
                Text(title)
                    .font(.system(.subheadline, weight: .semibold))
                    .lineLimit(1)
                    .minimumScaleFactor(0.86)
            }
            .foregroundStyle(prominent ? Color.black.opacity(0.86) : Palette.textPrimary)
            .padding(.horizontal, 18)
            .frame(height: 44)
            .background {
                if prominent {
                    Capsule().fill(Palette.amber)
                } else {
                    Capsule().fill(.ultraThinMaterial)
                        .overlay(Capsule().strokeBorder(Color.white.opacity(0.16), lineWidth: 0.6))
                }
            }
        }
        .buttonStyle(.plain)
    }
}

struct AmberProgressBar: View {
    var progress: Double
    var height: CGFloat = 4

    var body: some View {
        GeometryReader { proxy in
            ZStack(alignment: .leading) {
                Capsule().fill(Color.white.opacity(0.18))
                Capsule()
                    .fill(Palette.amber)
                    .frame(width: max(0, min(1, progress)) * proxy.size.width)
            }
        }
        .frame(height: height)
        .accessibilityHidden(true)
    }
}
