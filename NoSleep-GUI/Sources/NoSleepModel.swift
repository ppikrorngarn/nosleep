import SwiftUI
import AppKit
import Observation

@MainActor
@Observable
final class NoSleepModel {
    var sleepState: SleepState = .unknown
    // A user-initiated command in flight; the controls key off this. The background poll
    // never sets it, so it cannot disable the controls or swallow a click.
    var isBusy: Bool = false
    // Only a user-initiated command, which is what the progress spinner stands in for
    var isWorking: Bool = false
    var errorMessage: String = ""
    var needsSetup: Bool = false

    // The always-visible menu bar label. Setup-required wins over the sleep state:
    // a broken sudoers rule matters more than what pmset currently says.
    var menuBarIcon: String {
        needsSetup ? "⚠️" : sleepState.iconName
    }

    // Whether quitting needs the awake reminder first. Mirrors the TUI's quitReminder
    // rule: only an awake Mac warrants the interruption.
    func quitNeedsReminder() -> Bool {
        sleepState == .awake
    }

    // "Turn off & quit": restore normal sleep, then quit only if that succeeded.
    // Returns false with errorMessage set when the Mac must not be left silently awake.
    func turnOffForQuit() async -> Bool {
        await setSleepDisabled(false)
        return sleepState == .normal && errorMessage.isEmpty
    }

    @ObservationIgnored private let client = SleepClient()
    @ObservationIgnored private var pollTask: Task<Void, Never>?

    init() {
        startPolling()
    }

    // App-lifetime polling, started once at init. It must not live in a view's
    // .task: a menu bar popover's content view goes away when the popover closes, and the
    // status would go stale with it.
    func startPolling() {
        guard pollTask == nil else { return }
        pollTask = Task { [weak self] in
            await self?.refreshStatus(checkSetup: true)
            while !Task.isCancelled {
                try? await Task.sleep(nanoseconds: 5_000_000_000)
                await self?.pollStatus()
            }
        }
    }

    deinit {
        pollTask?.cancel()
    }

    // User-initiated refresh, and the launch read when `checkSetup` is true. The sudoers probe
    // runs only at launch, after setup, and after a failed on/off — never on the background poll.
    func refreshStatus(checkSetup: Bool = false) async {
        guard beginOperation(showProgress: true) else { return }
        defer { endOperation() }

        if checkSetup { needsSetup = await client.needsSetup() }
        await loadStatus()
    }

    // Background poll: yields to a running user action, takes no busy lock, and leaves
    // errorMessage and needsSetup untouched so a failed toggle's message is not wiped.
    func pollStatus() async {
        guard !isBusy else { return }
        await loadStatus()
    }

    func runSetup() async {
        guard beginOperation(showProgress: true) else { return }
        defer { endOperation() }

        do {
            try await client.setup()
            needsSetup = await client.needsSetup()
            await loadStatus()
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    func turnOn() async {
        await setSleepDisabled(true)
    }

    func turnOff() async {
        await setSleepDisabled(false)
    }

    private func setSleepDisabled(_ disabled: Bool) async {
        guard beginOperation(showProgress: true) else { return }
        defer { endOperation() }

        do {
            try await client.setDisabled(disabled)
            // Reflect the command that just succeeded, so a failed re-read cannot leave the
            // switch showing the opposite of what the system is actually doing
            sleepState = disabled ? .awake : .normal
        } catch SleepClient.ClientError.needsSetup {
            // The attempt itself reported that passwordless sudo is missing; show the setup panel.
            needsSetup = true
            return
        } catch {
            errorMessage = error.localizedDescription
            sleepState = .unknown
            // A failed toggle can mean the sudoers rule is gone; re-check so setup is offered
            needsSetup = await client.needsSetup()
        }

        do {
            sleepState = try await client.status()
        } catch {
            if errorMessage.isEmpty {
                errorMessage = "Sleep setting applied, but reading the status back failed: \(error.localizedDescription)"
            }
        }
    }

    // One command at a time: whoever passes this guard owns the flags until it ends
    private func beginOperation(showProgress: Bool) -> Bool {
        if isBusy { return false }
        isBusy = true
        isWorking = showProgress
        if showProgress { errorMessage = "" }
        return true
    }

    private func endOperation() {
        isWorking = false
        isBusy = false
    }

    // Reads status only. Setup detection and error clearing are deliberately left out so the
    // background poll cannot spawn the sudoers probe or wipe a failed toggle's message; a
    // user-initiated command clears errorMessage up front in beginOperation instead.
    private func loadStatus() async {
        do {
            sleepState = try await client.status()
        } catch {
            sleepState = .unknown
            errorMessage = error.localizedDescription
        }
    }
}
