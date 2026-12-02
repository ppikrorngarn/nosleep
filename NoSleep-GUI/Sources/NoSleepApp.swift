import SwiftUI

@main
struct NoSleepApp: App {
    // One model for the whole app, owned here rather than in a view, so the menu bar
    // label and the popover share one state and one poll loop.
    @State private var model = NoSleepModel()

    var body: some Scene {
        // .window style: the popover hosts the full ContentView. The poll loop lives in
        // the model, not in the popover's .task, because the content view goes away when
        // the popover closes and the menu bar label must stay truthful.
        MenuBarExtra {
            ContentView(model: model)
        } label: {
            Text(model.menuBarIcon)
        }
        .menuBarExtraStyle(.window)
    }
}