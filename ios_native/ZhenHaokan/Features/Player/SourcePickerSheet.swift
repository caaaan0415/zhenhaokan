import SwiftUI

struct SourcePickerSheet: View {
    let drama: Drama
    let onSelect: (SourceGroup) -> Void
    @Environment(AppModel.self) private var app
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            VStack(alignment: .leading, spacing: 3) {
                Text("选择片源")
                    .font(.system(.headline, weight: .bold))
                    .foregroundStyle(Palette.textPrimary)
                Text("\(drama.title) · 第\(app.library.entry(for: drama.id)?.episode ?? 1)集")
                    .font(Typography.caption)
                    .foregroundStyle(Palette.textSecondary)
            }
            ForEach(SourceSwitcher.selections(for: drama, app: app)) { selection in
                Button {
                    onSelect(selection.group)
                } label: {
                    HStack {
                        VStack(alignment: .leading, spacing: 2) {
                            Text(selection.group.title)
                                .font(.system(.subheadline, weight: .semibold))
                                .foregroundStyle(selection.enabled ? Palette.textPrimary : Palette.textTertiary)
                            Text(selection.enabled ? "可用" : "暂不可用")
                                .font(Typography.badge)
                                .foregroundStyle(Palette.textTertiary)
                        }
                        Spacer()
                        if selection.isCurrent {
                            Text("当前")
                                .font(Typography.badge)
                                .foregroundStyle(Palette.amber)
                                .padding(.horizontal, 8)
                                .padding(.vertical, 3)
                                .background(Palette.amber.opacity(0.16), in: Capsule())
                            Image(systemName: "checkmark")
                                .foregroundStyle(Palette.amber)
                        }
                    }
                    .padding(12)
                    .background(Palette.surface, in: RoundedRectangle(cornerRadius: 12, style: .continuous))
                }
                .buttonStyle(.plain)
                .disabled(!selection.enabled)
            }
            Text("站源是播放平台，不是清晰度。清晰度在「自动 / 画面」里调。")
                .font(Typography.badge)
                .foregroundStyle(Palette.textTertiary)
                .padding(.top, 2)
            Spacer(minLength: 0)
        }
        .padding(Metrics.pagePadding)
        .background(AppBackground())
    }
}
