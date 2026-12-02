import SwiftUI

@main
struct NoSleepApp: App {
    var body: some Scene {
        // A single Window (not WindowGroup) so Cmd+N cannot open a second ContentView with its
        // own model and poll loop, which would disagree with this one.
        Window("NoSleep", id: "main") {
            ContentView()
        }
        .windowResizability(.contentSize)
    }
}
