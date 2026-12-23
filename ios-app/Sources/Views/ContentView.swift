import SwiftUI

struct ContentView: View {
    @StateObject private var viewModel = AppViewModel()
    @Environment(\.scenePhase) private var scenePhase

    private let bgColor = Color("LaunchBg")

    var body: some View {
        ZStack {
            bgColor.ignoresSafeArea()

            if !viewModel.config.hasAnyRoute {
                OnboardingView(viewModel: viewModel)
            } else {
                GeometryReader { geo in
                    ZStack(alignment: .top) {
                        WebViewContainer(viewModel: viewModel)
                            .ignoresSafeArea(.container, edges: .bottom)

                        if geo.safeAreaInsets.top > 0 {
                            StatusBarScrollCatcher {
                                Task { @MainActor in
                                    let didScroll = await viewModel.bridge.scrollToTop()
                                    if didScroll {
                                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    }
                                }
                            }
                            .frame(width: geo.size.width, height: geo.safeAreaInsets.top)
                            .ignoresSafeArea(.container, edges: .top)
                        }
                    }
                }

                if viewModel.isOffline {
                    offlineOverlay
                } else if !viewModel.config.offlineModeEnabled && viewModel.isLoadingDirectOnline {
                    directOnlineLoadingOverlay
                }
            }

            if viewModel.shouldShowPendingUpdateBanner {
                VStack {
                    HStack(spacing: 10) {
                        Image(systemName: "arrow.down.circle.fill")
                            .font(.subheadline)
                            .foregroundStyle(.blue)
                        Text("界面有新版本")
                            .font(.footnote.weight(.medium))
                            .foregroundStyle(.primary)
                        Button("立即更新") {
                            viewModel.applyPendingBundleUpdate()
                        }
                        .font(.footnote.weight(.semibold))
                        .buttonStyle(.borderless)
                        Button {
                            viewModel.dismissPendingUpdateBanner()
                        } label: {
                            Image(systemName: "xmark")
                                .font(.caption2.weight(.semibold))
                                .foregroundStyle(.secondary)
                        }
                        .buttonStyle(.plain)
                        .accessibilityLabel("稍后更新")
                    }
                    .padding(.horizontal, 14)
                    .padding(.vertical, 9)
                    .background(.ultraThinMaterial, in: Capsule())
                    .overlay(Capsule().stroke(Color.primary.opacity(0.12), lineWidth: 1))
                    .shadow(color: .black.opacity(0.18), radius: 10, y: 4)
                    .padding(.top, 10)
                    Spacer()
                }
                .transition(.move(edge: .top).combined(with: .opacity))
            }

            if let toast = viewModel.toastMessage {
                VStack {
                    HStack(spacing: 8) {
                        Circle()
                            .fill(Color.green)
                            .frame(width: 7, height: 7)
                        Text(toast)
                            .font(.footnote.weight(.medium))
                            .foregroundStyle(.primary)
                            .lineLimit(2)
                    }
                    .padding(.horizontal, 14)
                    .padding(.vertical, 9)
                    .background(.ultraThinMaterial, in: Capsule())
                    .overlay(Capsule().stroke(Color.primary.opacity(0.12), lineWidth: 1))
                    .shadow(color: .black.opacity(0.18), radius: 10, y: 4)
                    .padding(.top, 10)
                    Spacer()
                }
                .transition(.move(edge: .top).combined(with: .opacity))
                .allowsHitTesting(false)
            }
        }
        .sheet(isPresented: $viewModel.showSettingsSheet) {
            NativeSettingsSheet(viewModel: viewModel)
        }
        .onReceive(NotificationCenter.default.publisher(for: UIApplication.willEnterForegroundNotification)) { _ in
            viewModel.onWillEnterForeground()
        }
        .onChange(of: scenePhase) { phase in
            if phase == .active {
                viewModel.onSceneBecomeActive()
            } else if phase == .inactive {
                viewModel.onSceneWillBackground()
            } else if phase == .background {
                viewModel.onSceneEnteredBackground()
            }
        }
        .onAppear {
            if viewModel.config.hasAnyRoute && viewModel.activeOrigin == nil {
                viewModel.onSceneBecomeActive()
            }
        }
        .onOpenURL { url in
            viewModel.handleIncomingURL(url)
        }
    }

    private var directOnlineLoadingOverlay: some View {
        VStack(spacing: 14) {
            ProgressView()
                .controlSize(.large)
            Text("正在连接服务器…")
                .font(.subheadline.weight(.medium))
                .foregroundStyle(.secondary)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(bgColor.opacity(0.92))
    }

    private var offlineOverlay: some View {
        VStack(spacing: 16) {
            Image(systemName: "wifi.exclamationmark")
                .font(.system(size: 40))
                .foregroundStyle(.orange)
            Text("暂时无法连接到 Mac")
                .font(.title3.weight(.semibold))
                .foregroundStyle(.primary)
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
