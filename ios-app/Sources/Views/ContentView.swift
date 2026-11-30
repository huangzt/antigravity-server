import SwiftUI

struct ContentView: View {
    @StateObject private var viewModel = AppViewModel()
    @Environment(\.scenePhase) private var scenePhase

    private let bgColor = Color(red: 11 / 255, green: 11 / 255, blue: 14 / 255)

    var body: some View {
        ZStack {
            bgColor.ignoresSafeArea()

            if !viewModel.config.hasAnyRoute {
                OnboardingView(viewModel: viewModel)
            } else {
                WebViewContainer(viewModel: viewModel)
                    .ignoresSafeArea(.container, edges: .bottom)

                if viewModel.isOffline {
                    offlineOverlay
                }
            }

            if let toast = viewModel.toastMessage {
                VStack {
                    HStack(spacing: 8) {
                        Circle()
                            .fill(Color.green)
                            .frame(width: 7, height: 7)
                        Text(toast)
                            .font(.footnote.weight(.medium))
                            .foregroundStyle(.white)
                            .lineLimit(2)
                    }
                    .padding(.horizontal, 14)
                    .padding(.vertical, 9)
                    .background(.ultraThinMaterial, in: Capsule())
                    .overlay(Capsule().stroke(Color.white.opacity(0.14), lineWidth: 1))
                    .shadow(color: .black.opacity(0.35), radius: 10, y: 4)
                    .padding(.top, 10)
                    Spacer()
                }
                .transition(.move(edge: .top).combined(with: .opacity))
                .allowsHitTesting(false)
            }
        }
        .preferredColorScheme(.dark)
        .sheet(isPresented: $viewModel.showSettingsSheet) {
            NativeSettingsSheet(viewModel: viewModel)
        }
        .onChange(of: scenePhase) { phase in
            if phase == .active {
                viewModel.onSceneBecomeActive()
            }
        }
        .onAppear {
            if viewModel.config.hasAnyRoute && viewModel.activeOrigin == nil {
                viewModel.onSceneBecomeActive()
            }
        }
    }

    private var offlineOverlay: some View {
        VStack(spacing: 16) {
            Image(systemName: "wifi.exclamationmark")
                .font(.system(size: 40))
                .foregroundStyle(.orange)
            Text("暂时无法连接到 Mac")
                .font(.title3.weight(.semibold))
                .foregroundStyle(.white)
            Text("请确认 agy-server 正在运行，或检查当前 Wi-Fi / 蜂窝网络与地址配置。")
                .font(.subheadline)
                .foregroundStyle(.secondary)
                .multilineTextAlignment(.center)
                .padding(.horizontal, 28)
            HStack(spacing: 12) {
                Button {
                    Task {
                        await viewModel.evaluateAndConnect(forceSwitch: true, showToastOnSwitch: true)
                    }
                } label: {
                    Text(viewModel.isRouting ? "连接中…" : "重试连接")
                        .frame(minWidth: 100)
                }
                .buttonStyle(.borderedProminent)
                .disabled(viewModel.isRouting)

                Button("网络设置") {
                    viewModel.showSettingsSheet = true
                }
                .buttonStyle(.bordered)
            }
        }
        .padding(24)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(bgColor.opacity(0.96))
    }
}
