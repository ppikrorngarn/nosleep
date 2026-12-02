import SwiftUI

struct ContentView: View {
    let model: NoSleepModel
    @State private var showQuitReminder = false

    var body: some View {
        VStack(spacing: 16) {
            Text("NoSleep · macOS")
                .font(.caption)
                .foregroundStyle(.secondary)

            if model.isWorking {
                ProgressView()
                    .progressViewStyle(CircularProgressViewStyle())
                    .padding(20)
                    .frame(height: 80)
            } else {
                StatusCard(state: model.sleepState)
            }

            if model.needsSetup {
                VStack(spacing: 8) {
                    Text("Setup Required")
                        .font(.headline)
                        .foregroundStyle(.red)
                    Text("The app needs permission to keep your Mac awake.")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .multilineTextAlignment(.center)

                    Button("Set Up Now") {
                        Task { await model.runSetup() }
                    }
                    .buttonStyle(.borderedProminent)
                    .tint(.red)
                    .disabled(model.isBusy)
                    .padding(.top, 4)
                }
                .padding()
                .background(Color.red.opacity(0.1))
                .cornerRadius(12)
            } else {
                Toggle(isOn: Binding(
                    get: { model.sleepState == .awake },
                    set: { newValue in
                        Task {
                            if newValue { await model.turnOn() } else { await model.turnOff() }
                        }
                    }
                )) {
                    Label("Keep awake", systemImage: "power")
                }
                .toggleStyle(.switch)
                .disabled(model.isBusy || model.sleepState == .unknown)
            }

            if model.sleepState == .awake {
                Text("⚠ Battery drain risk while your Mac is awake")
                    .foregroundStyle(.orange)
                    .font(.caption)
            } else {
                Text(" ")
                    .font(.caption)
            }

            if !model.errorMessage.isEmpty {
                Text(model.errorMessage)
                    .foregroundStyle(.red)
                    .font(.caption)
                    .multilineTextAlignment(.center)
            }

            HStack {
                Button("Refresh") {
                    Task { await model.refreshStatus() }
                }
                .buttonStyle(.link)
                .font(.caption)
                .disabled(model.isBusy)

                Spacer()

                Button("Quit") {
                    if model.quitNeedsReminder() {
                        showQuitReminder = true
                    } else {
                        NSApplication.shared.terminate(nil)
                    }
                }
                .buttonStyle(.link)
                .font(.caption)
                .disabled(model.isBusy)
            }

            // Inline, not a SwiftUI .alert: an alert attached to MenuBarExtra content is
            // dismissed together with the popover and never shows.
            if showQuitReminder {
                VStack(spacing: 8) {
                    Text("Sleep is still disabled")
                        .font(.headline)
                    Text("Your Mac will not sleep, even with the lid closed. Turn sleep back on before quitting?")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .multilineTextAlignment(.center)

                    Button("Turn off & quit") {
                        Task {
                            if await model.turnOffForQuit() {
                                NSApplication.shared.terminate(nil)
                            } else {
                                showQuitReminder = false
                            }
                        }
                    }
                    .buttonStyle(.borderedProminent)
                    .disabled(model.isBusy)

                    HStack(spacing: 16) {
                        Button("Quit anyway", role: .destructive) {
                            NSApplication.shared.terminate(nil)
                        }
                        .buttonStyle(.link)
                        .font(.caption)

                        Button("Cancel") {
                            showQuitReminder = false
                        }
                        .buttonStyle(.link)
                        .font(.caption)
                    }
                }
                .padding()
                .background(Color.orange.opacity(0.1))
                .cornerRadius(12)
            }
        }
        .padding(24)
        .frame(width: 320)
    }
}

struct StatusCard: View {
    let state: SleepState

    var body: some View {
        RoundedRectangle(cornerRadius: 12)
            .fill(state == .awake ? Color.orange.opacity(0.15) : Color.gray.opacity(0.15))
            .frame(height: 80)
            .overlay(alignment: .center, content: {
                VStack(spacing: 6) {
                    Text("\(state.iconName)  \(state.displayName)")
                        .font(.title2.bold())
                    Text(state.descriptionText)
                        .foregroundStyle(.secondary)
                        .font(.callout)
                }
            })
    }
}
