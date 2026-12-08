import Foundation

struct PlayerSession: Identifiable, Hashable {
    let id = UUID()
    var drama: Drama
    var episodeNumber: Int
    var startPosition: Double
    var localOnly: Bool
}
