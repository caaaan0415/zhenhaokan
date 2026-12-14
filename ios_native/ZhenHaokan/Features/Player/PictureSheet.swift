import SwiftUI

struct PictureSheet: View {
    @Bindable var model: PlayerModel
    @Environment(\.dismiss) private var dismiss

    private var qualityOptions: [Int] {
        var values = [0]
        for value in model.qualities where !values.contains(value) {
            values.append(value)
        }
        return values
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 18) {
            Text("画面")
                .font(.system(.headline, weight: .bold))
                .foregroundStyle(Palette.textPrimary)

            VStack(alignment: .leading, spacing: 8) {
                Text("清晰度")
                    .font(Typography.caption)
                    .foregroundStyle(Palette.textSecondary)
                LazyVGrid(columns: Array(repeating: GridItem(.flexible(), spacing: 8), count: 4), spacing: 8) {
                    ForEach(qualityOptions, id: \.self) { value in
                        Button {
                            model.setQuality(value)
                        } label: {
                            Text(qualityLabel(value))
                                .font(.system(.footnote, weight: .semibold))
                                .foregroundStyle(model.quality == value ? Palette.amber : Palette.textPrimary)
                                .frame(maxWidth: .infinity)
                                .frame(height: 38)
                                .background(
                                    RoundedRectangle(cornerRadius: 10, style: .continuous)
                                        .fill(model.quality == value ? Palette.amber.opacity(0.2) : Color.white.opacity(0.06))
                                )
                        }
                        .buttonStyle(.plain)
                    }
                }
            }

            VStack(alignment: .leading, spacing: 8) {
                Text("画面比例")
                    .font(Typography.caption)
                    .foregroundStyle(Palette.textSecondary)
                Picker("画面比例", selection: Binding(
                    get: { model.aspect },
                    set: { model.setAspect($0) }
                )) {
                    Text("适应").tag(VideoAspect.fit)
                    Text("填充").tag(VideoAspect.fill)
                }
                .pickerStyle(.segmented)
                .tint(Palette.amber)
            }

            VStack(alignment: .leading, spacing: 8) {
                HStack {
                    Text("画面亮度")
                        .font(Typography.caption)
                        .foregroundStyle(Palette.textSecondary)
                    Spacer()
                    Text("\(Int(model.pictureBrightness * 100))%")
                        .font(Typography.badge)
                        .foregroundStyle(Palette.textTertiary)
                }
                Slider(value: Binding(
                    get: { model.pictureBrightness },
                    set: { model.pictureBrightness = $0 }
                ), in: 0...1)
                .tint(Palette.amber)
            }

            VStack(alignment: .leading, spacing: 8) {
                HStack {
                    Text("屏幕亮度")
                        .font(Typography.caption)
                        .foregroundStyle(Palette.textSecondary)
                    Spacer()
                    Text("\(Int(model.brightness * 100))%")
                        .font(Typography.badge)
                        .foregroundStyle(Palette.textTertiary)
                }
                Slider(value: Binding(
                    get: { model.brightness },
                    set: { model.setBrightness($0) }
                ), in: 0...1)
                .tint(Palette.amber)
            }

            Spacer(minLength: 0)
        }
        .padding(Metrics.pagePadding)
        .background(AppBackground())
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
