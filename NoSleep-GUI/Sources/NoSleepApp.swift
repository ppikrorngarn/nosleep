import SwiftUI

@main
struct NoSleepApp: App {
    @State private var model = NoSleepModel()

    var body: some Scene {
        MenuBarExtra {
            ContentView(model: model)
        } label: {
            Text(model.menuBarIcon)
        }
        .menuBarExtraStyle(.window)
    }
}