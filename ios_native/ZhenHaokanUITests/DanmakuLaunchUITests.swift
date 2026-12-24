import XCTest

final class DanmakuLaunchUITests: XCTestCase {
    @MainActor
    func testDanmakuLoadsAtPlaybackStart() async throws {
        let app = XCUIApplication()
        app.launch()

        let watch = app.buttons["开始观看"].firstMatch
        XCTAssertTrue(watch.waitForExistence(timeout: 60), "发现页没有加载出推荐卡片")

        // 轮播会换卡片，点空了再点；用播放器顶栏的「第1集」确认播放器真的打开。
        let episodeLabel = app.staticTexts["第1集"]
        var playerOpened = false
        for _ in 0..<3 {
            watch.tap()
            playerOpened = episodeLabel.waitForExistence(timeout: 12)
            if playerOpened { break }
        }
        XCTAssertTrue(playerOpened, "点了开始观看但播放器没有打开")

        var failureToast = ""
        var playbackFailed = false
        let deadline = Date().addingTimeInterval(24)
        while Date() < deadline {
            if !playbackFailed {
                let failure = app.staticTexts.containing(
                    NSPredicate(format: "label CONTAINS '播放中断'")
                ).firstMatch
                if failure.exists {
                    playbackFailed = true
                }
            }
            let toasts = app.staticTexts.containing(
                NSPredicate(format: "label BEGINSWITH '弹幕加载失败'")
            ).firstMatch
            if toasts.exists {
                failureToast = toasts.label
                break
            }
            try? await Task.sleep(nanoseconds: 500_000_000)
        }
        print("DANMAKU_PROBE playbackFailed=\(playbackFailed) toast=\(failureToast.isEmpty ? "none" : failureToast)")

        let shot = app.screenshot()
        let attachment = XCTAttachment(screenshot: shot)
        attachment.name = "player-after-danmaku"
        attachment.lifetime = .keepAlways
        add(attachment)

        XCTAssertFalse(playbackFailed, "开播后播放失败")
        if !failureToast.isEmpty {
            XCTFail("开播即弹弹幕失败：\(failureToast)")
        }
    }
}