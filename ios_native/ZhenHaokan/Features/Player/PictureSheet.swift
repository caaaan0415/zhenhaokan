import SwiftUI

struct PictureOverlay: View {
    @Binding var adjustments: PictureAdjustments
    let aspect: VideoAspect
    let onAspect: (VideoAspect) -> Void
    let qualityOptions: [Int]
    let quality: Int
    let onQuality: (Int) -> Void
    let onClose: () -> Void
    let onCommit: (PictureAdjustments) -> Void
    @State private var selected: PictureParameter = .brightness

    private var adjustment: Binding<Double> {
        Binding(
            get: { adjustments[keyPath: selected.keyPath] },
            set: { adjustments[keyPath: selected.keyPath] = $0 }
        )
    }

    var body: some View {
        VStack(spacing: 8) {
            HStack(spacing: 8) {
                Image(systemName: "slider.horizontal.3")
                    .font(.system(size: 13, weight: .semibold))
                    .foregroundStyle(Palette.amber)
                Text(selected.title)
                    .font(.system(.caption, weight: .semibold))
                    .foregroundStyle(Palette.textPrimary)
                Text("\(Int(adjustment.wrappedValue * 100))%")
                    .font(Typography.badge)
                    .monospacedDigit()
                    .foregroundStyle(Palette.textSecondary)
                Spacer(minLength: 6)
                aspectPicker
                Button(action: onClose) {
                    Image(systemName: "xmark")
                        .font(.system(size: 11, weight: .bold))
                        .foregroundStyle(Palette.textSecondary)
                        .frame(width: 28, height: 28)
                        .background(Color.white.opacity(0.08), in: Circle())
                }
                .buttonStyle(.plain)
                .accessibilityLabel("关闭画面调整")
            }

            PictureValueSlider(value: adjustment, label: selected.title) { _ in
                onCommit(adjustments)
            }
            .frame(height: 28)

            HStack(spacing: 8) {
                Text("清晰度")
                    .font(Typography.badge)
                    .foregroundStyle(Palette.textSecondary)
                ScrollView(.horizontal) {
                    HStack(spacing: 6) {
                        ForEach(qualityOptions, id: \.self) { value in
                            Button {
                                onQuality(value)
                            } label: {
                                Text(qualityLabel(value))
                                    .font(.system(.caption2, weight: .semibold))
                                    .foregroundStyle(quality == value ? Palette.background : Palette.textPrimary)
                                    .padding(.horizontal, 10)
                                    .frame(height: 25)
                                    .background(
                                        Capsule().fill(quality == value ? Palette.amber : Color.white.opacity(0.08))
                                    )
                            }
                            .buttonStyle(.plain)
                            .accessibilityAddTraits(quality == value ? .isSelected : [])
                        }
                    }
                }
                .scrollIndicators(.hidden)
            }

            ScrollView(.horizontal) {
                HStack(spacing: 6) {
                    ForEach(PictureParameter.allCases) { parameter in
                        Button {
                            selected = parameter
                        } label: {
                            Text(parameter.title)
                                .font(.system(.caption2, weight: .semibold))
                                .foregroundStyle(selected == parameter ? Palette.background : Palette.textPrimary)
                                .padding(.horizontal, 10)
                                .frame(height: 25)
                                .background(
                                    Capsule().fill(selected == parameter ? Palette.amber : Color.white.opacity(0.08))
                                )
                        }
                        .buttonStyle(.plain)
                        .accessibilityAddTraits(selected == parameter ? .isSelected : [])
                    }
                }
            }
            .scrollIndicators(.hidden)
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 9)
        .background(.ultraThinMaterial, in: RoundedRectangle(cornerRadius: 16, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: 16, style: .continuous)
                .stroke(Color.white.opacity(0.14), lineWidth: 1)
        }
        .padding(.horizontal, 12)
        .padding(.bottom, 14)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .bottom)
        .zIndex(10)
    }

    // 画面比例：适应 / 填充，放在标头右侧，不占滑杆那几行。
    private var aspectPicker: some View {
        HStack(spacing: 0) {
            ForEach([VideoAspect.fit, VideoAspect.fill], id: \.self) { value in
                Button {
                    onAspect(value)
                } label: {
                    Text(value == .fit ? "适应" : "填充")
                        .font(.system(.caption2, weight: .semibold))
                        .foregroundStyle(aspect == value ? Palette.background : Palette.textPrimary)
                        .padding(.horizontal, 9)
                        .frame(height: 22)
                        .background(Capsule().fill(aspect == value ? Palette.amber : Color.clear))
                }
                .buttonStyle(.plain)
                .accessibilityAddTraits(aspect == value ? .isSelected : [])
            }
        }
        .padding(2)
        .background(Capsule().fill(Color.white.opacity(0.08)))
        .accessibilityElement(children: .contain)
        .accessibilityLabel("画面比例")
    }

    private func qualityLabel(_ value: Int) -> String {
        switch value {
        case 0: return "自动"
        case 1080: return "1080P"
        case 720: return "720P"
        case 480: return "480P"
        default: return value >= 1080 ? "1080P" : "\(value)P"
        }
    }
}

private enum PictureParameter: String, CaseIterable, Identifiable {
    case brightness, saturation, contrast, sharpness, hue, temperature, vignette

    var id: Self { self }

    var title: String {
        switch self {
        case .brightness: "亮度"
        case .saturation: "饱和度"
        case .contrast: "对比度"
        case .sharpness: "锐化"
        case .hue: "色调"
        case .temperature: "色温"
        case .vignette: "暗角"
        }
    }

    var keyPath: WritableKeyPath<PictureAdjustments, Double> {
        switch self {
        case .brightness: \.brightness
        case .saturation: \.saturation
        case .contrast: \.contrast
        case .sharpness: \.sharpness
        case .hue: \.hue
        case .temperature: \.temperature
        case .vignette: \.vignette
        }
    }
}

private struct PictureValueSlider: View {
    @Binding var value: Double
    let label: String
    let onCommit: (Double) -> Void
    @State private var draft = 0.5
    @State private var dragging = false

    var body: some View {
        GeometryReader { geometry in
            let width = max(geometry.size.width, 1)
            let travel = max(width - 20, 1)
            ZStack(alignment: .leading) {
                Capsule()
                    .fill(Color.white.opacity(0.28))
                    .frame(height: 3)
                    .padding(.horizontal, 10)
                Capsule()
                    .fill(Palette.amber)
                    .frame(width: max(0, travel * CGFloat(draft)), height: 3)
                    .padding(.leading, 10)
                Circle()
                    .fill(Palette.textPrimary)
                    .frame(width: 20, height: 20)
                    .overlay(Circle().stroke(Palette.amber, lineWidth: 2))
                    .offset(x: 10 + travel * CGFloat(draft) - 10)
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .contentShape(Rectangle())
            .gesture(
                DragGesture(minimumDistance: 0, coordinateSpace: .local)
                    .onChanged { event in
                        dragging = true
                        update(event.location.x, travel: travel)
                    }
                    .onEnded { event in
                        update(event.location.x, travel: travel)
                        dragging = false
                        onCommit(draft)
                    }
            )
        }
        .onAppear { draft = value }
        .onChange(of: value) { _, newValue in
            if !dragging { draft = newValue }
        }
        .accessibilityElement()
        .accessibilityLabel(label)
        .accessibilityValue("\(Int(draft * 100))%")
        .accessibilityAdjustableAction { direction in
            switch direction {
            case .increment: value = min(value + 0.05, 1)
            case .decrement: value = max(value - 0.05, 0)
            @unknown default: break
            }
        }
    }

    private func update(_ location: CGFloat, travel: CGFloat) {
        let next = min(max(Double((location - 10) / travel), 0), 1)
        draft = next
        // 拖动即写回绑定：画面实时跟着变；落盘仍只在松手时做一次。
        value = next
    }
}
