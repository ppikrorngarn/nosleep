import SwiftUI

@main
struct NoSleepApp: App {
    // One model for the whole app, owned here rather than in a view, so every surface
    // (window today, menu bar next) shares one state and one poll loop.
    @State private var model = NoSleepModel()

    var body: some Scene {
        // A single Window (not WindowGroup) so Cmd+N cannot open a second ContentView with its
        // own model and poll loop, which would disagree with this one.
        Window("NoSleep", id: "main") {
            ContentView(model: model)
                .task { model.startPolling() }
        }
        .windowResizability(.contentSize)
    }
}
