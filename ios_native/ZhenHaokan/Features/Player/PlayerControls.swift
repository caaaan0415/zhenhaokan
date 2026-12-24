import SwiftUI

struct PlayerScrubber: View {
    let position: Double
    let duration: Double
    let onSeek: (Double) -> Void
    @State private var dragging = false
    @State private var dragValue: Double = 0

    var body: some View {
        VStack(spacing: 4) {
            Slider(
                value: Binding(
                    get: { dragging ? dragValue : min(max(position, 0), max(duration, 1)) },
                    set: { dragValue = $0 }
                ),
                in: 0...max(duration, 1),
                onEditingChanged: { editing in
                    if editing {
                        dragValue = position
                        dragging = true
                    } else {
                        dragging = false
                        onSeek(dragValue)
                    }
                }
            )
            .tint(Palette.amber)
            HStack {
                Text(Self.timeLabel(dragging ? dragValue : position))
                Spacer()
                Text(Self.timeLabel(duration))
            }
            .font(.system(size: 11, weight: .medium).monospacedDigit())
            .foregroundStyle(Palette.textSecondary)
        }
    }

    static func timeLabel(_ seconds: Double) -> String {
        guard seconds.isFinite, seconds >= 0 else { return "0:00" }
        let total = Int(seconds.rounded())
        if total >= 3600 {
            return String(format: "%d:%02d:%02d", total / 3600, (total % 3600) / 60, total % 60)
        }
        return String(format: "%d:%02d", total / 60, total % 60)
    }
}

struct TransportControls: View {
    let state: PlayerState
    let canPrevious: Bool
    let canNext: Bool
    let onPrevious: () -> Void
    let onNext: () -> Void
    let onBack10: () -> Void
    let onForward10: () -> Void
    let onToggle: () -> Void
    var showsEpisodeSkip: Bool = true
    var showsSkipTen: Bool = true

    var body: some View {
        HStack(spacing: showsEpisodeSkip ? 26 : 42) {
            if showsSkipTen {
                transportButton("gobackward.10", size: 22, action: onBack10)
            }
            if showsEpisodeSkip {
                transportButton("backward.end.fill", size: 22, enabled: canPrevious, action: onPrevious)
            }
            Button(action: onToggle) {
                Image(systemName: playIcon)
                    .font(.system(size: 30, weight: .bold))
                    .foregroundStyle(Palette.textPrimary)
                    .frame(width: 58, height: 58)
                    .background(Circle().fill(.ultraThinMaterial))
                    .overlay(Circle().strokeBorder(Color.white.opacity(0.14), lineWidth: 0.6))
            }
            .buttonStyle(.plain)
            .accessibilityLabel(state == .playing ? "暂停" : "播放")
            if showsEpisodeSkip {
                transportButton("forward.end.fill", size: 22, enabled: canNext, action: onNext)
            }
            if showsSkipTen {
                transportButton("goforward.10", size: 22, action: onForward10)
            }
        }
        .frame(maxWidth: .infinity)
    }

    private var playIcon: String {
        switch state {
        case .playing, .buffering: return "pause.fill"
        default: return "play.fill"
        }
    }

    private func transportButton(_ icon: String, size: CGFloat, enabled: Bool = true, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            Image(systemName: icon)
                .font(.system(size: size, weight: .semibold))
                .foregroundStyle(enabled ? Palette.textPrimary : Palette.textTertiary)
                .frame(width: 44, height: 44)
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .disabled(!enabled)
    }
}

struct PlayerPill: View {
    let title: String
    var systemImage: String?
    var selected = false
    var action: () -> Void

    var body: some View {
        Button(action: action) {
            HStack(spacing: 4) {
                if let systemImage {
                    Image(systemName: systemImage).font(.system(size: 11, weight: .bold))
                }
                Text(title).font(.system(size: 12, weight: .semibold))
            }
            .foregroundStyle(selected ? Palette.amber : Palette.textPrimary)
            .padding(.horizontal, 11)
            .frame(height: 32)
            .background(
                Capsule().fill(selected ? Palette.amber.opacity(0.18) : Color.white.opacity(0.10))
            )
            .overlay(Capsule().strokeBorder(Color.white.opacity(selected ? 0.0 : 0.10), lineWidth: 0.6))
        }
        .buttonStyle(.plain)
    }
}

struct PlayerPillMenu<Content: View>: View {
    let title: String
    var selected = false
    @ViewBuilder var content: Content

    var body: some View {
        Menu {
            content
        } label: {
            HStack(spacing: 4) {
                Text(title).font(.system(size: 12, weight: .semibold))
                Image(systemName: "chevron.down").font(.system(size: 9, weight: .bold))
            }
            .foregroundStyle(selected ? Palette.amber : Palette.textPrimary)
            .padding(.horizontal, 11)
            .frame(height: 32)
            .background(Capsule().fill(selected ? Palette.amber.opacity(0.18) : Color.white.opacity(0.10)))
        }
        .menuIndicator(.hidden)
        #if os(macOS)
        .menuStyle(.borderlessButton)
        .tint(Palette.textPrimary)
        #endif
    }
}
