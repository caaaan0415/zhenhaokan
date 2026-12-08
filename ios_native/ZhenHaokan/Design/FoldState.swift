import SwiftUI

#if os(iOS)
import UIKit
#endif

@MainActor
@Observable
final class FoldState {
    struct Region: Equatable {
        enum Kind {
            case division
            case occlusion
        }

        var kind: Kind
        var frame: CGRect
        var margins: EdgeInsets
        var active: Bool
    }

    var regions: [Region] = []

    var isFoldable: Bool { !regions.isEmpty }

    var activeDivision: Region? {
        regions.first { $0.kind == .division && $0.active }
    }

    var activeOcclusion: Region? {
        regions.first { $0.kind == .occlusion && $0.active }
    }

    var gapWidth: CGFloat {
        guard let division = activeDivision else { return 0 }
        return division.frame.width >= division.frame.height
            ? division.frame.height
            : division.frame.width
    }

    var splitsVertically: Bool {
        guard let division = activeDivision else { return false }
        return division.frame.height > division.frame.width
    }
}

#if os(iOS)

struct ReservedRegionProbe: UIViewRepresentable {
    let onChange: ([FoldState.Region]) -> Void

    final class ProbeView: UIView {
        var onChange: (([FoldState.Region]) -> Void)?

        override func didMoveToWindow() {
            super.didMoveToWindow()
            report()
        }

        override func layoutSubviews() {
            super.layoutSubviews()
            report()
        }

        private func report() {
            guard #available(iOS 27.1, *) else {
                onChange?([])
                return
            }
            guard let window else {
                onChange?([])
                return
            }
            var result: [FoldState.Region] = []
            for region in window.reservedRegions(kind: .division, options: [.includeInactive]) {
                result.append(FoldState.Region(
                    kind: .division,
                    frame: convert(region.frame, from: window),
                    margins: EdgeInsets(
                        top: region.margins.top,
                        leading: region.margins.left,
                        bottom: region.margins.bottom,
                        trailing: region.margins.right
                    ),
                    active: region.isActive
                ))
            }
            for region in window.reservedRegions(kind: .occlusion, options: [.includeInactive]) {
                result.append(FoldState.Region(
                    kind: .occlusion,
                    frame: convert(region.frame, from: window),
                    margins: EdgeInsets(
                        top: region.margins.top,
                        leading: region.margins.left,
                        bottom: region.margins.bottom,
                        trailing: region.margins.right
                    ),
                    active: region.isActive
                ))
            }
            onChange?(result)
        }
    }

    func makeUIView(context: Context) -> ProbeView {
        let view = ProbeView()
        view.isUserInteractionEnabled = false
        view.backgroundColor = .clear
        view.onChange = onChange
        return view
    }

    func updateUIView(_ view: ProbeView, context: Context) {
        view.onChange = onChange
    }
}

#endif
