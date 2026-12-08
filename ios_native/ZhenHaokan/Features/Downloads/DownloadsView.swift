import SwiftUI

struct DownloadsView: View {
    @Environment(AppModel.self) private var app
    @State private var model = DownloadsModel()

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 16) {
                Text("下载")
                    .font(.system(size: 34, weight: .black))
                    .foregroundStyle(Palette.textPrimary)
                storageCard
                if model.loading {
                    LoadingBlock(height: 140)
                } else if let error = model.error {
                    ErrorStateView(message: error) { Task { await model.load(app: app) } }
                } else if model.jobs.isEmpty {
                    EmptyStateView(
                        icon: "arrow.down.circle",
                        title: "暂无下载任务",
                        message: "在剧集详情或播放页把单集加入下载，完成后可离线播放。"
                    )
                } else {
                    if !model.activeJobs.isEmpty {
                        section(title: "下载中", jobs: model.activeJobs)
                    }
                    if !model.otherJobs.isEmpty {
                        section(title: "已暂停", jobs: model.otherJobs)
                    }
                    if !model.finishedJobs.isEmpty {
                        section(title: "已完成", jobs: model.finishedJobs)
                    }
                }
            }
            .padding(.horizontal, Metrics.pagePadding)
            .padding(.top, 8)
            .padding(.bottom, 120)
        }
        .appPage()
        .onChange(of: app.channelsUnlocked) { _, _ in
            Task { await model.load(app: app) }
        }
        .task {
            await model.load(app: app)
            while !Task.isCancelled {
                try? await Task.sleep(nanoseconds: 1_500_000_000)
                if Task.isCancelled { break }
                if !model.activeJobs.isEmpty || model.jobs.isEmpty {
                    await model.load(app: app)
                }
            }
        }
    }

    private var storageCard: some View {
        HStack(spacing: 14) {
            VStack(alignment: .leading, spacing: 4) {
                Text("已用空间")
                    .font(Typography.caption)
                    .foregroundStyle(Palette.textSecondary)
                Text(model.storage?.usedLabel ?? "—")
                    .font(.system(.title3, weight: .bold))
                    .foregroundStyle(Palette.textPrimary)
            }
            Spacer()
            VStack(alignment: .trailing, spacing: 4) {
                Text("可用")
                    .font(Typography.caption)
                    .foregroundStyle(Palette.textSecondary)
                Text(model.storage?.freeLabel ?? "—")
                    .font(.system(.title3, weight: .bold))
                    .foregroundStyle(Palette.amber)
            }
        }
        .padding(14)
        .background(Palette.surface, in: RoundedRectangle(cornerRadius: Metrics.cardRadius, style: .continuous))
    }

    private func section(title: String, jobs: [DownloadJob]) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            SectionHeader(title: title)
            ForEach(jobs) { job in
                row(job)
            }
        }
    }

    private func row(_ job: DownloadJob) -> some View {
        HStack(spacing: 12) {
            CoverImage(drama: job.drama, maxPixel: 300)
                .frame(width: 56, height: 76)
                .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
            VStack(alignment: .leading, spacing: 5) {
                Text(job.drama.title)
                    .font(.system(.subheadline, weight: .semibold))
                    .foregroundStyle(Palette.textPrimary)
                    .lineLimit(1)
                Text("第\(job.episode.number)集 · \(job.stateLabel)")
                    .font(Typography.caption)
                    .foregroundStyle(Palette.textSecondary)
                if !job.completed {
                    AmberProgressBar(progress: job.progress, height: 3)
                }
                if !job.error.isEmpty {
                    Text(job.error)
                        .font(Typography.badge)
                        .foregroundStyle(.red.opacity(0.8))
                        .lineLimit(1)
                }
            }
            Spacer()
            controls(job)
        }
        .padding(10)
        .background(Palette.surface, in: RoundedRectangle(cornerRadius: 12, style: .continuous))
        .contentShape(Rectangle())
        .onTapGesture {
            if job.completed { model.play(job, app: app) }
        }
        .contextMenu {
            if job.active {
                Button("暂停", systemImage: "pause") {
                    Task { await model.control("pause", job: job, app: app) }
                }
            } else if job.resumable {
                Button("继续", systemImage: "play") {
                    Task { await model.control("resume", job: job, app: app) }
                }
            }
            if job.completed {
                Button("离线播放", systemImage: "play.circle") {
                    model.play(job, app: app)
                }
            }
            Button(role: .destructive) {
                Task { await model.remove(job, app: app) }
            } label: {
                Label("删除", systemImage: "trash")
            }
        }
    }

    @ViewBuilder
    private func controls(_ job: DownloadJob) -> some View {
        if job.completed {
            Button {
                model.play(job, app: app)
            } label: {
                Image(systemName: "play.circle.fill")
                    .font(.system(size: 26))
                    .foregroundStyle(Palette.amber)
            }
            .buttonStyle(.plain)
        } else if job.active {
            Button {
                Task { await model.control("pause", job: job, app: app) }
            } label: {
                Image(systemName: "pause.circle")
                    .font(.system(size: 24))
                    .foregroundStyle(Palette.textSecondary)
            }
            .buttonStyle(.plain)
        } else {
            Button {
                Task { await model.control("resume", job: job, app: app) }
            } label: {
                Image(systemName: "arrow.clockwise.circle")
                    .font(.system(size: 24))
                    .foregroundStyle(Palette.amber)
            }
            .buttonStyle(.plain)
        }
    }
}
