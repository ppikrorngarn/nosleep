import XCTest

// The quit-reminder rule, matching the TUI's quitReminder tests: only an awake Mac
// warrants the interruption; normal and unknown quit straight away. The model is
// compiled into the test bundle directly, like SudoersListing, so no app host is needed.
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