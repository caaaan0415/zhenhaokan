import SwiftUI

struct PlayerScrubber: View {
    let position: Double
    let duration: Double
    var inlineTimes = false
    let onSeek: (Double) -> Void
    @State private var dragging = false
    @State private var dragValue: Double = 0

    var body: some View {
        if inlineTimes {
            HStack(spacing: 8) {
                timeText(dragging ? dragValue : position)
                slider
                timeText(duration)
            }
        } else {
            VStack(spacing: 4) {
                slider
                HStack {
                    timeText(dragging ? dragValue : position)
                    Spacer()
                    timeText(duration)
                }
            }
        }
    }

    private var slider: some View {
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
    }

    private func timeText(_ seconds: Double) -> some View {
        Text(Self.timeLabel(seconds))
            .font(.system(size: 12, weight: .medium).monospacedDigit())
            .foregroundStyle(Palette.textSecondary)
            .frame(minWidth: 36)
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

    var body: some View {
        HStack(spacing: 26) {
            transportButton("gobackward.10", size: 22, action: onBack10)
            transportButton("backward.end.fill", size: 22, enabled: canPrevious, action: onPrevious)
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
            transportButton("forward.end.fill", size: 22, enabled: canNext, action: onNext)
            transportButton("goforward.10", size: 22, action: onForward10)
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

struct DeckMeter: View {
    let systemImage: String
    let label: String
    let value: Double
    var length: CGFloat = 128
    let onChange: (Double) -> Void

    var body: some View {
        VStack(spacing: 8) {
            Image(systemName: systemImage)
                .font(.system(size: 15, weight: .semibold))
                .foregroundStyle(.white)
                .frame(height: 18)
            GeometryReader { proxy in
                let height = max(proxy.size.height, 1)
                let amount = min(max(value, 0), 1)
                ZStack(alignment: .bottom) {
                    Capsule()
                        .fill(Color.white.opacity(0.28))
                    Capsule()
                        .fill(Color.white)
                        .frame(height: max(8, height * amount))
                }
                .frame(width: 5)
                .frame(maxWidth: .infinity, maxHeight: .infinity)
                .contentShape(Rectangle())
                .gesture(
                    DragGesture(minimumDistance: 0)
                        .onChanged { gesture in
                            let y = min(max(gesture.location.y, 0), height)
                            onChange(Double(1 - y / height))
                        }
                )
            }
            .frame(height: length)
        }
        .padding(.top, 12)
        .padding(.bottom, 14)
        .padding(.horizontal, 6)
        .frame(width: 40)
        .background(.ultraThinMaterial, in: RoundedRectangle(cornerRadius: 20, style: .continuous))
        .accessibilityElement()
        .accessibilityLabel(label)
        .accessibilityValue("\(Int((min(max(value, 0), 1) * 100).rounded()))%")
        .accessibilityAdjustableAction { direction in
            let step = direction == .increment ? 0.05 : -0.05
            onChange(min(max(value + step, 0), 1))
        }
    }
}

struct DeckTransport: View {
    let state: PlayerState
    var canPrevious = false
    var canNext = false
    let onPrevious: () -> Void
    let onNext: () -> Void
    let onBack10: () -> Void
    let onForward10: () -> Void
    let onToggle: () -> Void

    var body: some View {
        HStack(spacing: 6) {
            circleButton("gobackward.10", diameter: 40, icon: 15, label: "快退10秒", action: onBack10)
            circleButton("backward.end.fill", diameter: 40, icon: 15, label: "上一集", enabled: canPrevious, action: onPrevious)
            Button(action: onToggle) {
                Image(systemName: state == .playing || state == .buffering ? "pause.fill" : "play.fill")
                    .font(.system(size: 32, weight: .bold))
                    .foregroundStyle(.white)
                    .frame(width: 84, height: 84)
                    .background(Circle().fill(.ultraThinMaterial))
            }
            .buttonStyle(.plain)
            .accessibilityLabel(state == .playing ? "暂停" : "播放")
            circleButton("forward.end.fill", diameter: 40, icon: 15, label: "下一集", enabled: canNext, action: onNext)
            circleButton("goforward.10", diameter: 40, icon: 15, label: "快进10秒", action: onForward10)
        }
    }

    private func circleButton(_ icon: String, diameter: CGFloat, icon size: CGFloat, label: String, enabled: Bool = true, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            Image(systemName: icon)
                .font(.system(size: size, weight: .semibold))
                .foregroundStyle(enabled ? Color.white : Color.white.opacity(0.35))
                .frame(width: diameter, height: diameter)
                .background(Circle().fill(.ultraThinMaterial))
        }
        .buttonStyle(.plain)
        .disabled(!enabled)
        .accessibilityLabel(label)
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
    }
}
