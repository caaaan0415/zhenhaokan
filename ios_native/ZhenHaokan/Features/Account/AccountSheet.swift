import SwiftUI

struct AccountSheet: View {
    @Environment(AppModel.self) private var app
    @Environment(\.dismiss) private var dismiss
    @State private var mode = 0
    @State private var mobile = ""
    @State private var code = ""
    @State private var sending = false
    @State private var loggingIn = false
    @State private var qrImage: String?
    @State private var qrToken = ""
    @State private var qrStatus = "waiting"
    @State private var qrTask: Task<Void, Never>?

    private var donePlacement: ToolbarItemPlacement {
        #if os(iOS)
        .topBarTrailing
        #else
        .primaryAction
        #endif
    }

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 18) {
                    if app.account.loggedIn {
                        loggedIn
                    } else {
                        Picker("登录方式", selection: $mode) {
                            Text("扫码").tag(0)
                            Text("短信").tag(1)
                        }
                        .pickerStyle(.segmented)
                        if mode == 0 { qrSection } else { smsSection }
                    }
                }
                .padding(Metrics.pagePadding)
            }
            .background(AppBackground())
            .navigationTitle("红果账号")
            .inlineTitleChrome()
            .toolbar {
                ToolbarItem(placement: donePlacement) {
                    Button("完成") { dismiss() }
                }
            }
            .task {
                if !app.account.loggedIn, mode == 0 { await startQR() }
            }
            .onChange(of: mode) { _, value in
                if value == 0 && !app.account.loggedIn {
                    Task { await startQR() }
                } else {
                    qrTask?.cancel()
                }
            }
            .onDisappear { qrTask?.cancel() }
        }
        .tint(Palette.amber)
    }

    private var loggedIn: some View {
        VStack(alignment: .leading, spacing: 18) {
            HStack(spacing: 14) {
                Image(systemName: "person.crop.circle.fill")
                    .font(.system(size: 52))
                    .foregroundStyle(Palette.amber)
                VStack(alignment: .leading, spacing: 4) {
                    Text(app.account.name.isEmpty ? "红果用户" : app.account.name)
                        .font(.system(.headline, weight: .semibold))
                        .foregroundStyle(Palette.textPrimary)
                    Text(app.account.mobile.isEmpty ? "已登录" : app.account.mobile)
                        .font(Typography.caption)
                        .foregroundStyle(Palette.textSecondary)
                }
            }
            Text("登录后可以使用收藏、点赞、预约和云端历史。")
                .font(Typography.body)
                .foregroundStyle(Palette.textSecondary)
            GlassCapsuleButton(title: "退出登录", systemImage: "rectangle.portrait.and.arrow.right", prominent: false) {
                Task {
                    do {
                        app.account = try await app.api.hongguoLogout()
                        app.toast.show("已退出登录", style: .success)
                    } catch {
                        app.toast.show(error.localizedDescription, style: .error)
                    }
                }
            }
        }
    }

    private var qrSection: some View {
        VStack(spacing: 14) {
            Group {
                if let qrImage, !qrImage.isEmpty {
                    QRCodeView(value: qrImage)
                        .frame(width: 220, height: 220)
                        .padding(10)
                        .background(Color.white, in: RoundedRectangle(cornerRadius: 16, style: .continuous))
                } else {
                    RoundedRectangle(cornerRadius: 16, style: .continuous)
                        .fill(Color.white.opacity(0.06))
                        .frame(width: 220, height: 220)
                        .overlay(ProgressView().tint(Palette.amber))
                }
            }
            Text(qrStatusText)
                .font(Typography.body)
                .foregroundStyle(Palette.textSecondary)
            GlassCapsuleButton(title: "刷新二维码", systemImage: "arrow.clockwise") {
                Task { await startQR() }
            }
        }
        .frame(maxWidth: .infinity)
    }

    private var qrStatusText: String {
        switch qrStatus {
        case "confirmed": return "登录成功"
        case "scanned": return "已扫码，请在手机上确认"
        case "expired": return "二维码已过期，请刷新"
        default: return "用红果 App 扫码登录"
        }
    }

    private var smsSection: some View {
        VStack(alignment: .leading, spacing: 12) {
            TextField("手机号", text: $mobile)
                .modifier(NumberPadField())
                .textContentType(.telephoneNumber)
                .padding(12)
                .background(Palette.surface, in: RoundedRectangle(cornerRadius: 12, style: .continuous))
            HStack(spacing: 10) {
                TextField("验证码", text: $code)
                    .modifier(NumberPadField())
                    .padding(12)
                    .background(Palette.surface, in: RoundedRectangle(cornerRadius: 12, style: .continuous))
                GlassCapsuleButton(title: sending ? "发送中" : "获取验证码") {
                    guard !sending else { return }
                    sending = true
                    Task {
                        do {
                            try await app.api.hongguoSendCode(mobile)
                            app.toast.show("验证码已发送", style: .success)
                        } catch {
                            app.toast.show(error.localizedDescription, style: .error)
                        }
                        sending = false
                    }
                }
            }
            GlassCapsuleButton(title: loggingIn ? "登录中" : "登录", systemImage: "person.badge.key", prominent: true) {
                guard !loggingIn else { return }
                loggingIn = true
                Task {
                    do {
                        app.applyLogin(try await app.api.hongguoSmsLogin(mobile: mobile, code: code))
                        app.toast.show("登录成功", style: .success)
                        dismiss()
                    } catch {
                        app.toast.show(error.localizedDescription, style: .error)
                    }
                    loggingIn = false
                }
            }
        }
    }


    private func startQR() async {
        qrTask?.cancel()
        do {
            let session = try await app.api.hongguoQrStart()
            qrImage = session.image
            qrToken = session.token
            qrStatus = session.status
            pollQR(token: session.token)
        } catch {
            app.toast.show(error.localizedDescription, style: .error)
        }
    }

    private func pollQR(token: String) {
        qrTask?.cancel()
        qrTask = Task {
            for _ in 0..<120 {
                try? await Task.sleep(nanoseconds: 2_000_000_000)
                guard !Task.isCancelled else { return }
                do {
                    let (session, account) = try await app.api.hongguoQrPoll(token: token)
                    AppLog.account.notice("QR poll status=\(session.status, privacy: .public) loggedIn=\(account?.loggedIn ?? false, privacy: .public)")
                    qrStatus = session.status
                    if let account, account.loggedIn {
                        AppLog.account.notice("QR login success name=\(account.name, privacy: .public)")
                        app.applyLogin(account)
                        app.toast.show("登录成功", style: .success)
                        dismiss()
                        return
                    }
                    if session.status == "expired" { return }
                } catch {
                    continue
                }
            }
        }
    }
}

struct QRCodeView: View {
    let value: String

    var body: some View {
        if let data = Data(base64Encoded: value), let image = PlatformImage(data: data) {
            PlatformImageView(image: image, interpolationNone: true)
                .scaledToFit()
        } else if let url = URL(string: value), value.hasPrefix("http") {
            AsyncImage(url: url) { phase in
                switch phase {
                case .success(let image): image.resizable().scaledToFit()
                default: ProgressView().tint(Palette.amber)
                }
            }
        } else {
            ProgressView().tint(Palette.amber)
        }
    }
}

private struct NumberPadField: ViewModifier {
    func body(content: Content) -> some View {
        #if os(iOS)
        content.keyboardType(.numberPad)
        #else
        content
        #endif
    }
}
