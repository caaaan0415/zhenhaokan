import SwiftUI

struct RootView: View {
    @Environment(AppModel.self) private var app
    @Environment(\.scenePhase) private var scenePhase

    var body: some View {
        Group {
            switch app.phase {
            case .launching:
                LaunchView()
            case .failed(let message):
                CoreFailureView(message: message) {
                    Task { await app.start() }
                }
            case .ready:
                MainTabs()
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(AppBackground())
        .overlay { if let busy = app.busy { BusyOverlay(title: busy) } }
        .overlay(alignment: .top) {
            VStack(spacing: 0) {
                if case AppModel.Phase.ready = app.phase, let alert = app.reservations.pendingAlert {
                    ReservationBanner(drama: alert, play: {
                        app.reservations.dismissAlert()
                        app.play(alert)
                    }, dismiss: {
                        app.reservations.dismissAlert()
                    })
                }
                if case AppModel.Phase.ready = app.phase, let update = app.chase.pendingUpdate {
                    ChaseBanner(update: update, play: {
                        app.chase.dismissUpdate()
                        app.play(update.drama)
                    }, dismiss: {
                        app.chase.dismissUpdate()
                    })
                }
                ToastLayer()
            }
            .animation(Motion.soft, value: "\(app.reservations.pendingAlert?.id ?? "")|\(app.chase.pendingUpdate?.id ?? "")")
        }
        .onChange(of: scenePhase) { _, newPhase in
            if newPhase == .active {
                Task { await app.reservations.check(app: app) }
                Task { await app.chase.check(app: app) }
            }
        }
        .animation(Motion.quick, value: app.phase.key)
        .environment(\.appGlassEnabled, app.settings.glass)
    }
}

private extension AppModel.Phase {
    var key: Int {
        switch self {
        case .launching: return 0
        case .ready: return 1
        case .failed: return 2
        }
    }
}

struct LaunchView: View {
    var body: some View {
        VStack(spacing: 18) {
            Text("真好看")
                .font(.system(size: 34, weight: .black))
                .foregroundStyle(Palette.textPrimary)
            ProgressView()
                .tint(Palette.amber)
            Text("正在载入本地核心")
                .font(Typography.caption)
                .foregroundStyle(Palette.textSecondary)
        }
    }
}

struct CoreFailureView: View {
    let message: String
    let retry: () -> Void

    var body: some View {
        VStack(spacing: 16) {
            Image(systemName: "exclamationmark.triangle.fill")
                .font(.system(size: 40))
                .foregroundStyle(Palette.amber)
            Text("本地核心没有就绪")
                .font(Typography.section)
                .foregroundStyle(Palette.textPrimary)
            Text(message)
                .font(Typography.body)
                .foregroundStyle(Palette.textSecondary)
                .multilineTextAlignment(.center)
                .padding(.horizontal, 28)
            GlassCapsuleButton(title: "重试", systemImage: "arrow.clockwise", prominent: true, action: retry)
        }
        .padding(24)
    }
}
