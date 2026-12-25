// SPDX-License-Identifier: MIT
import SwiftUI

struct ContentView: View {
    @EnvironmentObject private var store: RackLumeStore
    @State private var selectedTab: Int = 0

    var body: some View {
        if !store.isAuthenticated {
            SetupView()
        } else {
            TabView(selection: $selectedTab) {
                OverviewView(selectedTab: $selectedTab)
                    .tabItem { Label("Wall", systemImage: "square.grid.2x2.fill") }
                    .tag(0)

                ThermalView()
                    .tabItem { Label("Thermal", systemImage: "thermometer.medium") }
                    .tag(1)

                RackView()
                    .tabItem { Label("Rack", systemImage: "server.rack") }
                    .tag(2)

                ProblemsView()
                    .tabItem { Label("Alerts", systemImage: "exclamationmark.triangle.fill") }
                    .badge(store.problemCount)
                    .tag(3)

                SettingsView()
                    .tabItem { Label("Settings", systemImage: "gearshape.fill") }
                    .tag(4)
            }
            .background(RLTheme.bg)
        }
    }
}
