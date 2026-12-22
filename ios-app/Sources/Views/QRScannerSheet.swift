import AVFoundation
import SwiftUI
import UIKit

struct QRScannerSheet: View {
    let onScanned: (String) -> Void
    @Environment(\.dismiss) private var dismiss

    @State private var authStatus: AVAuthorizationStatus = AVCaptureDevice.authorizationStatus(for: .video)
    @State private var torchOn: Bool = false
    @State private var errorHint: String?

    var body: some View {
        ZStack {
            Color.black.ignoresSafeArea()

            switch authStatus {
            case .authorized:
                QRCameraPreview(
                    torchOn: $torchOn,
                    onCode: { code in
                        guard let url = URL(string: code.trimmingCharacters(in: .whitespacesAndNewlines)),
                              let scheme = url.scheme?.lowercased(),
                              (scheme == "http" || scheme == "https"),
                              url.host != nil else {
                            errorHint = "这不是有效的服务器二维码，请扫描电脑端 Antigravity Server 控制台的二维码"
                            return false
                        }
                        UINotificationFeedbackGenerator().notificationOccurred(.success)
                        onScanned(code.trimmingCharacters(in: .whitespacesAndNewlines))
                        dismiss()
                        return true
                    },
                    onFailure: { msg in
                        errorHint = msg
                    }
                )
                .ignoresSafeArea()

                scannerOverlay

            case .notDetermined:
                VStack(spacing: 14) {
                    ProgressView()
                        .tint(.white)
                    Text("正在请求相机权限…")
                        .font(.subheadline)
                        .foregroundStyle(.white.opacity(0.85))
                }

            default:
                VStack(spacing: 16) {
                    Image(systemName: "camera.fill")
                        .font(.system(size: 40))
                        .foregroundStyle(.secondary)
                    Text("未开启相机权限")
                        .font(.title3.weight(.semibold))
                        .foregroundStyle(.white)
                    Text("请在 iPhone「设置 → Antigravity → 相机」中允许访问相机，以便扫码自动配置。")
                        .font(.subheadline)
                        .foregroundStyle(.secondary)
                        .multilineTextAlignment(.center)
                        .padding(.horizontal, 28)
                    HStack(spacing: 12) {
                        Button("前往系统设置") {
                            if let url = URL(string: UIApplication.openSettingsURLString) {
                                UIApplication.shared.open(url)
                            }
                        }
                        .buttonStyle(.borderedProminent)

                        Button("取消") { dismiss() }
                            .buttonStyle(.bordered)
                    }
                }
            }
        }
        .preferredColorScheme(.dark)
        .onAppear {
            requestCameraIfNeeded()
        }
    }

    private var scannerOverlay: some View {
        VStack {
            HStack {
                Button {
                    dismiss()
                } label: {
                    Image(systemName: "xmark")
                        .font(.system(size: 16, weight: .semibold))
                        .foregroundStyle(.white)
                        .frame(width: 38, height: 38)
                        .background(.ultraThinMaterial, in: Circle())
                }

                Spacer()

                Text("扫描服务器二维码")
                    .font(.headline)
                    .foregroundStyle(.white)

                Spacer()

                Button {
                    torchOn.toggle()
                } label: {
                    Image(systemName: torchOn ? "flashlight.on.fill" : "flashlight.off.fill")
                        .font(.system(size: 16, weight: .semibold))
                        .foregroundStyle(torchOn ? .yellow : .white)
                        .frame(width: 38, height: 38)
                        .background(.ultraThinMaterial, in: Circle())
                }
            }
            .padding(.horizontal, 20)
            .padding(.top, 18)

            Spacer()

            RoundedRectangle(cornerRadius: 24, style: .continuous)
                .stroke(
                    LinearGradient(
                        colors: [Color(red: 79 / 255, green: 142 / 255, blue: 247 / 255), Color(red: 139 / 255, green: 92 / 255, blue: 246 / 255)],
                        startPoint: .topLeading,
                        endPoint: .bottomTrailing
                    ),
                    lineWidth: 3
                )
                .frame(width: 240, height: 240)
                .shadow(color: Color(red: 79 / 255, green: 142 / 255, blue: 247 / 255).opacity(0.45), radius: 14)

            Spacer()

            VStack(spacing: 8) {
                if let errorHint {
                    Text(errorHint)
                        .font(.footnote.weight(.medium))
                        .foregroundStyle(.orange)
                        .multilineTextAlignment(.center)
                        .padding(.horizontal, 16)
                        .padding(.vertical, 8)
                        .background(.ultraThinMaterial, in: RoundedRectangle(cornerRadius: 12, style: .continuous))
                }
                Text("对准电脑端 Antigravity Server 页面上的二维码，扫码后将自动保存地址并完成登录")
                    .font(.footnote)
                    .foregroundStyle(.white.opacity(0.85))
                    .multilineTextAlignment(.center)
                    .padding(.horizontal, 28)
            }
            .padding(.bottom, 38)
        }
    }

    private func requestCameraIfNeeded() {
        let current = AVCaptureDevice.authorizationStatus(for: .video)
        authStatus = current
        if current == .notDetermined {
            AVCaptureDevice.requestAccess(for: .video) { granted in
                DispatchQueue.main.async {
                    authStatus = granted ? .authorized : .denied
                }
            }
        }
    }
}

private struct QRCameraPreview: UIViewControllerRepresentable {
    @Binding var torchOn: Bool
    let onCode: (String) -> Bool
    let onFailure: (String) -> Void

    func makeUIViewController(context: Context) -> QRScannerViewController {
        let vc = QRScannerViewController()
        vc.onCode = onCode
        vc.onFailure = onFailure
        return vc
    }

    func updateUIViewController(_ uiViewController: QRScannerViewController, context: Context) {
        uiViewController.setTorch(torchOn)
    }
}

private final class ScannerSessionController: @unchecked Sendable {
    let session = AVCaptureSession()
    private let queue = DispatchQueue(label: "com.antigravity.qr.session")
    private var isConfigured = false
    private var hasAcceptedCode = false

    func configure(delegate: QRScannerViewController, onFailure: @escaping @Sendable (String) -> Void) {
        queue.async { [weak self, weak delegate] in
            guard let self, !self.isConfigured else { return }
            self.session.beginConfiguration()

            guard let device = AVCaptureDevice.default(for: .video),
                  let input = try? AVCaptureDeviceInput(device: device),
                  self.session.canAddInput(input) else {
                self.session.commitConfiguration()
                onFailure("当前设备不支持相机扫码（请使用真机，或返回手动输入地址）")
                return
            }
            self.session.addInput(input)

            let output = AVCaptureMetadataOutput()
            guard self.session.canAddOutput(output) else {
                self.session.commitConfiguration()
                onFailure("无法初始化二维码识别组件")
                return
            }
            self.session.addOutput(output)
            if let delegate {
                output.setMetadataObjectsDelegate(delegate, queue: DispatchQueue.main)
            }
            output.metadataObjectTypes = [.qr]

            self.session.commitConfiguration()
            self.isConfigured = true
            self.session.startRunning()
        }
    }

    func startIfReady() {
        queue.async { [weak self] in
            guard let self, self.isConfigured, !self.session.isRunning, !self.hasAcceptedCode else { return }
            self.session.startRunning()
        }
    }

    func stop() {
        queue.async { [weak self] in
            guard let self, self.session.isRunning else { return }
            self.session.stopRunning()
        }
    }

    func markAcceptedAndStop() {
        queue.async { [weak self] in
            guard let self else { return }
            self.hasAcceptedCode = true
            if self.session.isRunning {
                self.session.stopRunning()
            }
        }
    }
}

private final class QRScannerViewController: UIViewController, AVCaptureMetadataOutputObjectsDelegate {
    var onCode: ((String) -> Bool)?
    var onFailure: ((String) -> Void)?

    private let controller = ScannerSessionController()
    private var previewLayer: AVCaptureVideoPreviewLayer?
    private var hasAcceptedCode = false

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = .black

        let preview = AVCaptureVideoPreviewLayer(session: controller.session)
        preview.videoGravity = .resizeAspectFill
        preview.frame = view.bounds
        view.layer.addSublayer(preview)
        previewLayer = preview

        controller.configure(delegate: self) { [weak self] msg in
            Task { @MainActor in
                self?.onFailure?(msg)
            }
        }
    }

    override func viewDidLayoutSubviews() {
        super.viewDidLayoutSubviews()
        previewLayer?.frame = view.bounds
    }

    override func viewWillAppear(_ animated: Bool) {
        super.viewWillAppear(animated)
        controller.startIfReady()
    }

    override func viewWillDisappear(_ animated: Bool) {
        super.viewWillDisappear(animated)
        setTorch(false)
        controller.stop()
    }

    func setTorch(_ on: Bool) {
        guard let device = AVCaptureDevice.default(for: .video), device.hasTorch else { return }
        do {
            try device.lockForConfiguration()
            device.torchMode = on ? .on : .off
            device.unlockForConfiguration()
        } catch {}
    }

    nonisolated func metadataOutput(
        _ output: AVCaptureMetadataOutput,
        didOutput metadataObjects: [AVMetadataObject],
        from connection: AVCaptureConnection
    ) {
        let values: [String] = metadataObjects.compactMap { obj in
            guard let readable = obj as? AVMetadataMachineReadableCodeObject,
                  readable.type == .qr,
                  let val = readable.stringValue,
                  !val.isEmpty else { return nil }
            return val
        }
        guard !values.isEmpty else { return }
        MainActor.assumeIsolated {
            guard !hasAcceptedCode else { return }
            for val in values {
                if onCode?(val) == true {
                    hasAcceptedCode = true
                    controller.markAcceptedAndStop()
                    break
                }
            }
        }
    }
}
