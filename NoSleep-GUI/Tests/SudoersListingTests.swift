import XCTest

// Tests against captured `sudo -l` listings (LC_ALL=C format). The parser is exercised
// as-is; these are characterization tests, not a licence to change its behaviour here.
final class SudoersListingTests: XCTestCase {
    private let defaultsHeader = """
    Matching Defaults entries for tester on this host:
        env_reset, mail_badpass, secure_path=/usr/bin:/bin:/usr/sbin:/sbin

    User tester may run the following commands on this host:
    """

    func testPasswordlessRuleForBothCommands() {
        let listing = defaultsHeader + "\n" + """
            (ALL) NOPASSWD: /usr/bin/pmset -a disablesleep 0, /usr/bin/pmset -a disablesleep 1
        """
        XCTAssertTrue(SudoersListing.grantsRequiredCommandsWithoutPassword(listing))
    }

    func testPasswordlessRulesOnSeparateLines() {
        let listing = defaultsHeader + "\n" + """
            (ALL) NOPASSWD: /usr/bin/pmset -a disablesleep 0
            (ALL) NOPASSWD: /usr/bin/pmset -a disablesleep 1
        """
        XCTAssertTrue(SudoersListing.grantsRequiredCommandsWithoutPassword(listing))
    }

    func testAdminAllRuleStillNeedsPassword() {
        let listing = defaultsHeader + "\n" + """
            (ALL) ALL
        """
        XCTAssertFalse(SudoersListing.grantsRequiredCommandsWithoutPassword(listing))
    }

    func testOnlyOneCommandGranted() {
        let listing = defaultsHeader + "\n" + """
            (ALL) NOPASSWD: /usr/bin/pmset -a disablesleep 1
        """
        XCTAssertFalse(SudoersListing.grantsRequiredCommandsWithoutPassword(listing))
    }

    func testMixedTagsPasswdAfterNoPasswd() {
        let listing = defaultsHeader + "\n" + """
            (ALL) NOPASSWD: /usr/bin/pmset -a disablesleep 0, PASSWD: /usr/bin/pmset -a disablesleep 1
        """
        XCTAssertFalse(SudoersListing.grantsRequiredCommandsWithoutPassword(listing))
    }

    func testMixedTagsNoPasswdAfterPasswd() {
        let listing = defaultsHeader + "\n" + """
            (ALL) PASSWD: /usr/bin/pmset -a disablesleep 0, NOPASSWD: /usr/bin/pmset -a disablesleep 1
        """
        XCTAssertFalse(SudoersListing.grantsRequiredCommandsWithoutPassword(listing))
    }

    // A broad "NOPASSWD: ALL" grant covers both commands without naming them.
    func testNoPasswdAllIsRecognised() {
        let listing = defaultsHeader + "\n" + """
            (ALL) NOPASSWD: ALL
        """
        XCTAssertTrue(SudoersListing.grantsRequiredCommandsWithoutPassword(listing))
    }

    func testAnotherUsersRuleIsNotCounted() {
        // A sudoers-file line for another account is not a "(runas) ..." entry of the
        // invoking user's listing, so it must not grant anything.
        let listing = defaultsHeader + "\n" + """
            otheruser ALL=(ALL) NOPASSWD: /usr/bin/pmset -a disablesleep 0, /usr/bin/pmset -a disablesleep 1
        """
        XCTAssertFalse(SudoersListing.grantsRequiredCommandsWithoutPassword(listing))
    }

    func testEmptyAndHeaderOnlyListings() {
        XCTAssertFalse(SudoersListing.grantsRequiredCommandsWithoutPassword(""))
        XCTAssertFalse(SudoersListing.grantsRequiredCommandsWithoutPassword(defaultsHeader))
    }
}