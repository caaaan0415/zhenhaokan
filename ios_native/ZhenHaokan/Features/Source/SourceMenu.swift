import SwiftUI

struct SourceMenuContent: View {
    let drama: Drama
    var episode: Int?
    var position: Double?
    @Environment(AppModel.self) private var app

    var body: some View {
        ForEach(SourceSwitcher.selections(for: drama, app: app)) { selection in
            Button {
                Task {
                    await app.switchSource(
                        for: drama,
                        to: selection.group,
                        episode: episode ?? app.library.entry(for: drama.id)?.episode,
                        position: position ?? app.library.entry(for: drama.id)?.position
                    )
                }
            } label: {
                Label(
                    selection.title,
                    systemImage: selection.isCurrent ? "checkmark" : "play.circle"
                )
            }
            .disabled(!selection.enabled)
        }
    }
}

struct PosterPreviewCard: View {
    let drama: Drama

    var body: some View {
        PosterArtwork(drama: drama)
            .frame(width: 220, height: 300)
    }
}
