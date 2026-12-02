import XCTest

@MainActor
final class QuitReminderTests: XCTestCase {
    func testAwakeNeedsReminder() {
        let model = NoSleepModel()
        model.sleepState = .awake
        XCTAssertTrue(model.quitNeedsReminder())
    }

    func testNormalQuitsSilently() {
        let model = NoSleepModel()
        model.sleepState = .normal
        XCTAssertFalse(model.quitNeedsReminder())
    }

    func testUnknownQuitsSilently() {
        let model = NoSleepModel()
        model.sleepState = .unknown
        XCTAssertFalse(model.quitNeedsReminder())
    }
}