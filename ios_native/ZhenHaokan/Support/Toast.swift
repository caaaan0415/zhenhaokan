import Observation
import SwiftUI

@MainActor
@Observable
final class ToastCenter {
    enum Style {
        case info
        case error
        case success

        var icon: String {
            switch self {
            case .info: return "info.circle.fill"
            case .error: return "exclamationmark.triangle.fill"
            case .success: return "checkmark.circle.fill"
            }
        }

        var tint: Color {
            switch self {
            case .info: return Palette.textPrimary
            case .error: return Color(hex: 0xFF6B6B)
            case .success: return Palette.amber
            }
        }
    }

    struct Message: Identifiable {
        let id = UUID()
        let text: String
        let style: Style
    }

    private(set) var current: Message?
    private var dismissTask: Task<Void, Never>?

    func show(_ text: String, style: Style = .info) {
        dismissTask?.cancel()
        let message = Message(text: text, style: style)
        current = message
        dismissTask = Task { [weak self] in
            try? await Task.sleep(nanoseconds: 2_800_000_000)
            guard !Task.isCancelled else { return }
            if self?.current?.id == message.id {
                self?.current = nil
            }
        }
    }
}

struct ToastLayer: View {
    @Environment(ToastCenter.self) private var toast

    var body: some View {
        VStack {
            if let message = toast.current {
                HStack(spacing: 8) {
                    Image(systemName: message.style.icon)
                        .font(.system(size: 14, weight: .bold))
                        .foregroundStyle(message.style.tint)
                    Text(message.text)
                        .font(.system(.footnote, weight: .medium))
                        .foregroundStyle(Palette.textPrimary)
                        .lineLimit(3)
                }
                .padding(.horizontal, 16)
                .padding(.vertical, 11)
                .background {
                    Capsule().fill(.regularMaterial)
                        .overlay(Capsule().strokeBorder(Color.white.opacity(0.14), lineWidth: 0.6))
                }
                .padding(.horizontal, 24)
                .padding(.top, 8)
                .transition(.move(edge: .top).combined(with: .opacity))
                .accessibilityAddTraits(.isStaticText)
            }
            Spacer()
        }
        .animation(Motion.soft, value: toast.current?.id)
        .allowsHitTesting(false)
    }
}
