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

    var proppedSplit: Region? {
        guard let division = activeDivision else { return nil }
        guard division.frame.width > division.frame.height, division.frame.height > 8, division.frame.minY > 8 else { return nil }
        return division
    }

    func apply(_ next: [Region]) {
        if next == regions { return }
        regions = next
    }
}

#if os(iOS)

struct ReservedRegionProbe: UIViewRepresentable {
    let onChange: ([FoldState.Region]) -> Void

    final class ProbeView: UIView {
        var onChange: (([FoldState.Region]) -> Void)?
        private var attached = true
        private var last: [FoldState.Region] = []

        override func didMoveToWindow() {
            super.didMoveToWindow()
            attached = window != nil
            report()
        }

        override func layoutSubviews() {
            super.layoutSubviews()
            report()
        }

        private func report() {
            guard attached, let window else { return }
            let next: [FoldState.Region]
            if #available(iOS 27.1, *) {
                next = Self.regions(in: window, convertedBy: self)
            } else {
                next = []
            }
            if next == last { return }
            last = next
            let callback = onChange
            DispatchQueue.main.async { [weak self] in
                guard let self, self.attached, self.window != nil else { return }
                callback?(next)
            }
        }

        @available(iOS 27.1, *)
        private static func regions(in window: UIWindow, convertedBy view: UIView) -> [FoldState.Region] {
            var result: [FoldState.Region] = []
            for region in window.reservedRegions(kind: .division, options: [.includeInactive]) {
                result.append(regionItem(.division, region, view, window))
            }
            for region in window.reservedRegions(kind: .occlusion, options: [.includeInactive]) {
                result.append(regionItem(.occlusion, region, view, window))
            }
            return result
        }

        @available(iOS 27.1, *)
        private static func regionItem(_ kind: FoldState.Region.Kind, _ region: UIView.ReservedRegion, _ view: UIView, _ window: UIWindow) -> FoldState.Region {
            FoldState.Region(
                kind: kind,
                frame: quantize(view.convert(region.frame, from: window)),
                margins: EdgeInsets(
                    top: quantize(region.margins.top),
                    leading: quantize(region.margins.left),
                    bottom: quantize(region.margins.bottom),
                    trailing: quantize(region.margins.right)
                ),
                active: region.isActive
            )
        }

        private static func quantize(_ value: CGFloat) -> CGFloat {
            (value * 2).rounded() / 2
        }

        private static func quantize(_ rect: CGRect) -> CGRect {
            CGRect(
                x: quantize(rect.origin.x),
                y: quantize(rect.origin.y),
                width: quantize(rect.size.width),
                height: quantize(rect.size.height)
            )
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
