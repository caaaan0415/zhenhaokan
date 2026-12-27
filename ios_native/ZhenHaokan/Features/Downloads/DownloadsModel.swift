import Foundation

@MainActor
@Observable
final class DownloadsModel {
    var jobs: [DownloadJob] = []
    var storage: StorageInfo?
    var error: String?
    var loading = false

    nonisolated init() {}

    var activeJobs: [DownloadJob] { jobs.filter(\.active) }
    var finishedJobs: [DownloadJob] { jobs.filter(\.completed) }
    var otherJobs: [DownloadJob] { jobs.filter { !$0.active && !$0.completed } }

    func load(app: AppModel) async {
        if jobs.isEmpty { loading = true }
        await FFmpegDecoder.decryptCompletedDownloads()
        do {
            let all = try await app.api.downloads()
            jobs = all.filter { app.channelsUnlocked || $0.drama.source == "hongguo" }
            storage = try? await app.api.storage()
            error = nil
        } catch {
            self.error = error.localizedDescription
        }
        loading = false
    }

    func control(_ command: String, job: DownloadJob, app: AppModel) async {
        do {
            try await app.api.controlDownloads(command, id: job.id)
            await load(app: app)
        } catch {
            app.toast.show(error.localizedDescription, style: .error)
        }
    }

    func remove(_ job: DownloadJob, app: AppModel) async {
        await control("delete", job: job, app: app)
        app.toast.show("已删除下载", style: .success)
    }

    func play(_ job: DownloadJob, app: AppModel) {
        app.play(job.drama, episode: job.episode.number, position: 0, localOnly: true)
    }
}
