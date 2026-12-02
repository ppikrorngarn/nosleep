import Foundation

// Parses captured `sudo -l` listings to decide whether the user already has passwordless
// rights for the commands nosleep needs. Kept apart from SleepClient so it can be
// unit-tested against captured listings without running sudo.
enum SudoersListing {
    // The sudoers rule only grants these two exact commands, so both have to be covered.
    static let requiredCommands = [
        "/usr/bin/pmset -a disablesleep 0",
        "/usr/bin/pmset -a disablesleep 1",
    ]

    // Entries in `sudo -l` output look like "(runas) TAG: command, command"; a tag applies to every
    // command after it on that line.
    static func grantsRequiredCommandsWithoutPassword(_ listing: String) -> Bool {
        var passwordless: Set<String> = []

        for line in listing.split(separator: "\n") {
            let entries = line.trimmingCharacters(in: .whitespaces)
            guard entries.hasPrefix("("), let runAsEnd = entries.firstIndex(of: ")") else { continue }

            var withoutPassword = false
            for entry in entries[entries.index(after: runAsEnd)...].split(separator: ",") {
                var command = entry.trimmingCharacters(in: .whitespaces)
                while let colon = command.firstIndex(of: ":") {
                    let tag = String(command[..<colon])
                    guard tag.range(of: "^[A-Z_]+$", options: .regularExpression) != nil else { break }
                    if tag == "NOPASSWD" { withoutPassword = true }
                    if tag == "PASSWD" { withoutPassword = false }
                    command = String(command[command.index(after: colon)...]).trimmingCharacters(in: .whitespaces)
                }
                if withoutPassword { passwordless.insert(command) }
            }
        }

        // A broad "NOPASSWD: ALL" grant covers both commands without naming them.
        if passwordless.contains("ALL") { return true }
        return requiredCommands.allSatisfy(passwordless.contains)
    }
}