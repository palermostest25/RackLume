// SPDX-License-Identifier: MIT
import SwiftUI

@main
struct RackLumeApp: App {
    @StateObject private var store = RackLumeStore()
    @Environment(\.scenePhase) private var scenePhase

    var body: some Scene {
        WindowGroup {
            ContentView()
                .environmentObject(store)
                .preferredColorScheme(.dark)
                .tint(RLTheme.teal)
                .onChange(of: scenePhase) { _, phase in
                    switch phase {
                    case .active:
                        if store.isAuthenticated { store.startStreaming() }
                    case .background:
                        store.stopStreaming()
                    default:
                        break
                    }
                }
        }
    }
}
