import SwiftUI

struct NativeSettingsSheet: View {
    @ObservedObject var viewModel: AppViewModel
    @ObservedObject private var push = PushCoordinator.shared
    @ObservedObject private var liveActivity = LiveActivityManager.shared
    @Environment(\.dismiss) private var dismiss

    @State private var publicDraft: String = ""
    @State private var newLANDraft: String = ""
    @State private var preferLAN: Bool = true
    @State private var pushEnabled: Bool = true
    @State private var liveActivityEnabled: Bool = true
    @State private var isSendingTestLA: Bool = false
    @State private var lanError: String?
    @State private var showScanner: Bool = false

    var body: some View {
        NavigationStack {
            Form {
                Section("当前连接") {
                    HStack {
                        VStack(alignment: .leading, spacing: 4) {
                            HStack(spacing: 6) {
                                Circle()
                                    .fill(viewModel.isOffline ? Color.red : (viewModel.activeKind == .lan ? Color.green : Color.blue))
                                    .frame(width: 8, height: 8)
                                Text(viewModel.isOffline ? "未连接" : viewModel.activeKind.displayName)
                                    .font(.headline)
                                if let ms = viewModel.activeLatencyMs, !viewModel.isOffline {
                                    Text("\(ms)ms")
                                        .font(.caption.monospacedDigit())
                                        .foregroundStyle(.secondary)
                                }
                            }
                            Text(viewModel.activeOrigin ?? "尚未选择线路")
                                .font(.caption)
                                .foregroundStyle(.secondary)
                        }
                        Spacer()
                        if viewModel.isRouting {
                            ProgressView()
                        }
                    }

                    Button {
                        showScanner = true
                    } label: {
                        Label("扫描电脑端二维码（自动配地址并登录）", systemImage: "qrcode.viewfinder")
                    }

                    Button {
                        Task {
                            await viewModel.evaluateAndConnect(forceSwitch: true, showToastOnSwitch: true)
                        }
                    } label: {
                        Label("重新测速并自动选最快线路", systemImage: "bolt.horizontal.circle")
                    }
                    .disabled(viewModel.isRouting)

                    Toggle("在家/公司优先使用局域网直连", isOn: $preferLAN)
                        .onChange(of: preferLAN) { newVal in
                            viewModel.setPreferLAN(newVal)
                        }
                }

                if !viewModel.probeResults.isEmpty {
                    Section("可用线路（点击立即切换）") {
                        ForEach(viewModel.probeResults) { item in
                            Button {
                                guard item.origin != viewModel.activeOrigin else { return }
                                let curAlive = viewModel.probeResults.first(where: { $0.origin == viewModel.activeOrigin })?.reachable ?? false
                                Task {
                                    await viewModel.switchToRoute(
                                        item.origin,
                                        kind: item.kind,
                                        latencyMs: item.latencyMs,
                                        currentReachable: curAlive,
                                        showToast: true
                                    )
                                    dismiss()
                                }
                            } label: {
                                HStack {
                                    VStack(alignment: .leading, spacing: 2) {
                                        Text(item.displayHost)
                                            .font(.subheadline.weight(.medium))
                                            .foregroundStyle(.primary)
                                        Text(item.kind.displayName)
                                            .font(.caption)
                                            .foregroundStyle(.secondary)
                                    }
                                    Spacer()
                                    if item.origin == viewModel.activeOrigin {
                                        Text("当前")
                                            .font(.caption.weight(.semibold))
                                            .foregroundStyle(.green)
                                    } else if item.reachable, let ms = item.latencyMs {
                                        Text("\(ms)ms")
                                            .font(.caption.monospacedDigit())
                                            .foregroundStyle(.green)
                                    } else {
                                        Text("不可达")
                                            .font(.caption)
                                            .foregroundStyle(.secondary)
                                    }
                                }
                            }
                        }
                    }
                }

                Section("公网域名") {
                    HStack {
                        TextField("https://your-domain.example.com", text: $publicDraft)
                            .textInputAutocapitalization(.never)
                            .autocorrectionDisabled()
                            .keyboardType(.URL)
                        Button("保存") {
                            viewModel.updatePublicURL(publicDraft)
                            viewModel.showToast("已保存公网地址")
                        }
                        .buttonStyle(.bordered)
                    }
                }

                Section {
                    ForEach(viewModel.config.lanURLs, id: \.self) { lan in
                        Text(lan)
                            .font(.subheadline)
                    }
                    .onDelete { offsets in
                        for idx in offsets {
                            let target = viewModel.config.lanURLs[idx]
                            viewModel.removeLANURL(target)
                        }
                    }

                    HStack {
                        TextField("新增局域网地址，如 192.168.3.21:8765", text: $newLANDraft)
                            .textInputAutocapitalization(.never)
                            .autocorrectionDisabled()
                            .keyboardType(.URL)
                        Button("添加") {
                            if viewModel.addLANURL(newLANDraft) {
                                newLANDraft = ""
                                lanError = nil
                            } else {
                                lanError = "地址格式不正确"
                            }
                        }
                        .buttonStyle(.bordered)
                    }
                    if let lanError {
                        Text(lanError)
                            .font(.caption)
                            .foregroundStyle(.red)
                    }
                } header: {
                    Text("局域网直连地址")
                } footer: {
                    Text("登录成功后，App 也会自动同步 Mac 当前的 Wi-Fi / 有线局域网地址。")
                }

                Section("iPhone 原生推送") {
                    Toggle("接收推送通知", isOn: $pushEnabled)
                        .onChange(of: pushEnabled) { newVal in
                            if newVal != viewModel.config.pushEnabled {
                                viewModel.setPushEnabled(newVal)
                            }
                        }

                    HStack {
                        Text("推送状态")
                        Spacer()
                        Text(apnsStatusText)
                            .font(.subheadline)
                            .foregroundStyle(apnsStatusColor)
                    }

                    if pushEnabled && push.deviceTokenHex != nil {
                        HStack {
                            Text("推送环境")
                            Spacer()
                            Text(push.isSandbox ? "开发签名 (Sandbox)" : "正式签名 (Production)")
                                .font(.caption)
                                .foregroundStyle(.secondary)
                        }
                    }

                    if pushEnabled {
                        if push.authorizationStatus == .denied {
                            Button("前往系统设置开启通知权限") {
                                if let url = URL(string: UIApplication.openSettingsURLString) {
                                    UIApplication.shared.open(url)
                                }
                            }
                        } else {
                            Button {
                                viewModel.sendTestPush()
                            } label: {
                                Label("发送一条测试推送", systemImage: "bell.badge")
                            }
                        }
                    }
                }

                Section {
                    Toggle("灵动岛与锁屏实时状态", isOn: $liveActivityEnabled)
                        .onChange(of: liveActivityEnabled) { newVal in
                            if newVal != viewModel.config.liveActivityEnabled {
                                viewModel.setLiveActivityEnabled(newVal)
                            }
                        }

                    HStack {
                        Text("当前状态")
                        Spacer()
                        Text(liveActivityStatusText)
                            .font(.subheadline)
                            .foregroundStyle(liveActivityStatusColor)
                    }

                    if liveActivityEnabled {
                        if !liveActivity.systemActivitiesEnabled {
                            Button("前往系统设置开启「实时活动」") {
                                if let url = URL(string: UIApplication.openSettingsURLString) {
                                    UIApplication.shared.open(url)
                                }
                            }
                        } else if liveActivity.supportsPushToStart {
                            Button {
                                guard !isSendingTestLA else { return }
                                isSendingTestLA = true
                                Task {
                                    await viewModel.sendTestLiveActivity()
                                    isSendingTestLA = false
                                }
                            } label: {
                                HStack {
                                    Label(isSendingTestLA ? "正在发送测试卡片…" : "发送灵动岛测试卡片", systemImage: "sparkles.rectangle.stack")
                                    if isSendingTestLA {
                                        Spacer()
                                        ProgressView()
                                    }
                                }
                            }
                            .disabled(isSendingTestLA || liveActivity.pushToStartTokenHex == nil)
                        }
                    }
                } header: {
                    Text("灵动岛与锁屏进度")
                } footer: {
                    Text("Agent 开始干活时，锁屏和灵动岛会自动亮起实时进度卡片；任务完成后灵动岛自动收起，锁屏「已完成」卡片会保留 10 分钟，轻点即可直达对话。")
                }

                Section("页面") {
                    Button {
                        viewModel.bridge.reload()
                        dismiss()
                    } label: {
                        Label("刷新当前页面", systemImage: "arrow.clockwise")
                    }
                }
            }
            .navigationTitle("网络与推送设置")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .confirmationAction) {
                    Button("完成") { dismiss() }
                }
            }
            .onAppear {
                publicDraft = viewModel.config.publicURL
                preferLAN = viewModel.config.preferLAN
                pushEnabled = viewModel.config.pushEnabled
                liveActivityEnabled = viewModel.config.liveActivityEnabled
                liveActivity.refreshSystemStatus()
            }
        }
        .sheet(isPresented: $showScanner) {
            QRScannerSheet { code in
                if let err = viewModel.handleScannedQR(code) {
                    viewModel.showToast(err)
                } else {
                    dismiss()
                }
            }
        }
    }

    private var apnsStatusText: String {
        if !pushEnabled {
            return "已关闭"
        }
        if push.authorizationStatus == .denied {
            return "系统通知已关闭"
        }
        if push.deviceTokenHex == nil {
            return "等待真机授权"
        }
        if push.serverAPNSConfigured == false {
            return "电脑端尚未开启推送服务"
        }
        return "已就绪"
    }

    private var apnsStatusColor: Color {
        if !pushEnabled {
            return .secondary
        }
        if push.deviceTokenHex != nil && push.serverAPNSConfigured != false && push.authorizationStatus != .denied {
            return .green
        }
        return .orange
    }

    private var liveActivityStatusText: String {
        if !liveActivityEnabled {
            return "已关闭"
        }
        if !liveActivity.systemActivitiesEnabled {
            return "系统实时活动未开启"
        }
        if !liveActivity.supportsPushToStart {
            return "需 iOS 17.2+ 自动弹出"
        }
        if liveActivity.pushToStartTokenHex == nil {
            return "等待系统激活"
        }
        let apnsReady = liveActivity.serverAPNSConfigured ?? push.serverAPNSConfigured
        if apnsReady == false {
            return "电脑端尚未开启推送服务"
        }
        if !liveActivity.serverSynced {
            return "等待连接并同步"
        }
        return "已就绪"
    }

    private var liveActivityStatusColor: Color {
        if !liveActivityEnabled {
            return .secondary
        }
        let apnsReady = liveActivity.serverAPNSConfigured ?? push.serverAPNSConfigured
        if liveActivity.systemActivitiesEnabled && liveActivity.pushToStartTokenHex != nil && liveActivity.serverSynced && apnsReady != false {
            return .green
        }
        return .orange
    }
}
