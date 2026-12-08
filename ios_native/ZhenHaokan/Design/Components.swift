import SwiftUI

struct ScreenTitle: View {
    let title: String
    var subtitle: String?

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            if let subtitle {
                Text(subtitle)
                    .font(.system(size: 13, weight: .semibold))
                    .foregroundStyle(Palette.amber)
            }
            Text(title)
                .font(.system(size: 34, weight: .black))
                .foregroundStyle(Palette.textPrimary)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}

struct SectionHeader: View {
    let title: String
    var actionTitle: String?
    var action: (() -> Void)?

    var body: some View {
        HStack {
            Text(title)
                .font(Typography.section)
                .foregroundStyle(Palette.textPrimary)
            Spacer()
            if let actionTitle, let action {
                Button(actionTitle, action: action)
                    .font(Typography.caption)
                    .foregroundStyle(Palette.amber)
                    .buttonStyle(.plain)
            }
        }
    }
}

struct TagChip: View {
    let text: String
    var tint: Color = Palette.textSecondary

    var body: some View {
        Text(text)
            .font(Typography.badge)
            .foregroundStyle(tint)
            .padding(.horizontal, 7)
            .padding(.vertical, 3)
            .background(Color.white.opacity(0.08), in: Capsule())
    }
}

struct SegmentedTabs: View {
    let titles: [String]
    @Binding var selection: Int

    var body: some View {
        HStack(spacing: 2) {
            ForEach(titles.indices, id: \.self) { index in
                let selected = selection == index
                Button {
                    selection = index
                } label: {
                    Text(titles[index])
                        .font(.system(.footnote, weight: selected ? .bold : .medium))
                        .foregroundStyle(selected ? Palette.amber : Palette.textSecondary)
                        .frame(minWidth: 48, minHeight: 40)
                        .padding(.horizontal, 6)
                        .background(
                            Capsule().fill(selected ? Palette.amber.opacity(0.15) : Color.clear)
                        )
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityAddTraits(selected ? [.isSelected, .isButton] : .isButton)
            }
        }
        .padding(3)
        .background {
            Capsule().fill(.ultraThinMaterial)
                .overlay(Capsule().strokeBorder(Color.white.opacity(0.10), lineWidth: 0.6))
        }
    }
}

struct EmptyStateView: View {
    let icon: String
    let title: String
    var message: String?
    var actionTitle: String?
    var action: (() -> Void)?

    var body: some View {
        VStack(spacing: 10) {
            Image(systemName: icon)
                .font(.system(size: 30, weight: .regular))
                .foregroundStyle(Palette.textTertiary)
            Text(title)
                .font(.system(.subheadline, weight: .semibold))
                .foregroundStyle(Palette.textSecondary)
            if let message {
                Text(message)
                    .font(Typography.caption)
                    .foregroundStyle(Palette.textTertiary)
                    .multilineTextAlignment(.center)
            }
            if let actionTitle, let action {
                GlassCapsuleButton(title: actionTitle, prominent: true, action: action)
                    .padding(.top, 4)
            }
        }
        .frame(maxWidth: .infinity)
        .padding(.vertical, 36)
    }
}

struct ErrorStateView: View {
    let message: String
    var retry: (() -> Void)?

    var body: some View {
        EmptyStateView(
            icon: "exclamationmark.triangle",
            title: "加载失败",
            message: message,
            actionTitle: retry == nil ? nil : "重试",
            action: retry
        )
    }
}

struct LoadingBlock: View {
    var height: CGFloat = 120

    var body: some View {
        RoundedRectangle(cornerRadius: Metrics.cardRadius, style: .continuous)
            .fill(Color.white.opacity(0.05))
            .frame(height: height)
            .overlay(ProgressView().tint(Palette.amber))
    }
}

struct BusyOverlay: View {
    let title: String

    var body: some View {
        ZStack {
            Color.black.opacity(0.35).ignoresSafeArea()
            HStack(spacing: 10) {
                ProgressView().tint(Palette.amber)
                Text(title)
                    .font(.system(.subheadline, weight: .medium))
                    .foregroundStyle(Palette.textPrimary)
            }
            .padding(.horizontal, 18)
            .padding(.vertical, 14)
            .background(.regularMaterial, in: Capsule())
            .overlay(Capsule().strokeBorder(Color.white.opacity(0.12), lineWidth: 0.6))
        }
        .transition(.opacity)
    }
}

struct GlassToolbar<Content: View>: View {
    @ViewBuilder var content: Content

    var body: some View {
        GlassSurface(cornerRadius: 24, padding: EdgeInsets(top: 6, leading: 8, bottom: 6, trailing: 8)) {
            content
        }
    }
}
