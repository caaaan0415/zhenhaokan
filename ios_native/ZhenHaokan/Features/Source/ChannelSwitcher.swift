import SwiftUI

struct ChannelSwitcher: View {
    @Environment(AppModel.self) private var app

    var body: some View {
        if app.channelsUnlocked {
            Menu {
                Section("红果") {
                    Button {
                        app.setChannel(.hongguo)
                    } label: {
                        channelLabel(.hongguo)
                    }
                }
                Section("黄果") {
                    ForEach([SourceChannel.huangguoVideo, .huangguoAI, .huangguoLegacy]) { channel in
                        Button {
                            app.setChannel(channel)
                        } label: {
                            channelLabel(channel)
                        }
                    }
                }
                Section("其他") {
                    ForEach([SourceChannel.dsd, .huangju]) { channel in
                        Button {
                            app.setChannel(channel)
                        } label: {
                            channelLabel(channel)
                        }
                    }
                }
                Section("短剧") {
                    ForEach([SourceChannel.beabox, .duanjuOne, .jinguoduanju]) { channel in
                        Button {
                            app.setChannel(channel)
                        } label: {
                            channelLabel(channel)
                        }
                    }
                }
                Section("影视") {
                    ForEach([SourceChannel.ikanbot, .sorani]) { channel in
                        Button {
                            app.setChannel(channel)
                        } label: {
                            channelLabel(channel)
                        }
                    }
                }
                Section("成人") {
                    ForEach([SourceChannel.chaoliu, .hanime1, .missav]) { channel in
                        Button {
                            app.setChannel(channel)
                        } label: {
                            channelLabel(channel)
                        }
                    }
                }
            } label: {
                label
            }
            .menuStyle(.button)
            .buttonStyle(.plain)
            .accessibilityLabel("切换频道，当前\(app.currentChannel.title)")
        } else {
            label
                .onTapGesture {
                    app.toast.show("长按 3 秒或右键可解锁其他频道", style: .info)
                }
                .onLongPressGesture(minimumDuration: 3) {
                    app.showChannelPassword = true
                }
                .accessibilityLabel("长按输入密码解锁其他频道")
        }
    }

    private var label: some View {
        HStack(spacing: 5) {
            Text("真好看")
                .font(.system(size: 13, weight: .bold))
                .foregroundStyle(Palette.amber)
                .lineLimit(1)
            if app.currentChannel != .hongguo {
                Text(app.currentChannel.shortTitle)
                    .font(.system(size: 13, weight: .semibold))
                    .foregroundStyle(Palette.textPrimary)
                    .lineLimit(1)
            }
            if app.channelsUnlocked {
                Image(systemName: "chevron.down")
                    .font(.system(size: 8, weight: .black))
                    .foregroundStyle(Palette.amber.opacity(0.75))
            }
        }
        .padding(.horizontal, 10)
        .frame(height: 38)
        .background(Capsule().fill(.ultraThinMaterial))
        .overlay(Capsule().strokeBorder(Color.white.opacity(0.12), lineWidth: 0.6))
    }

    @ViewBuilder
    private func channelLabel(_ channel: SourceChannel) -> some View {
        if app.currentChannel == channel {
            Label("\(channel.title) · \(channel.caption)", systemImage: "checkmark")
        } else {
            Text("\(channel.title) · \(channel.caption)")
        }
    }
}
