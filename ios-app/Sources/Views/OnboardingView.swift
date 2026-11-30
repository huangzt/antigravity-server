import SwiftUI

struct OnboardingView: View {
    @ObservedObject var viewModel: AppViewModel
    @State private var publicInput: String = ""
    @State private var lanInput: String = ""
    @State private var validationError: String?
    @State private var showScanner: Bool = false

    private let bgColor = Color(red: 11 / 255, green: 11 / 255, blue: 14 / 255)
    private let cardColor = Color(red: 22 / 255, green: 22 / 255, blue: 28 / 255)

    var body: some View {
        ZStack {
            bgColor.ignoresSafeArea()
            ScrollView {
                VStack(alignment: .leading, spacing: 22) {
                    Spacer(minLength: 28)

                    VStack(alignment: .leading, spacing: 10) {
                        ZStack {
                            RoundedRectangle(cornerRadius: 16, style: .continuous)
                                .fill(
                                    LinearGradient(
                                        colors: [Color(red: 79 / 255, green: 142 / 255, blue: 247 / 255), Color(red: 139 / 255, green: 92 / 255, blue: 246 / 255)],
                                        startPoint: .topLeading,
                                        endPoint: .bottomTrailing
                                    )
                                )
                                .frame(width: 56, height: 56)
                            Image(systemName: "sparkles")
                                .font(.system(size: 26, weight: .semibold))
                                .foregroundStyle(.white)
                        }

                        Text("连接你的 Antigravity")
                            .font(.system(size: 26, weight: .bold))
                            .foregroundStyle(.white)

                        Text("填一次地址，以后在家或公司连 Wi-Fi 会自动走局域网直连，出门自动切回公网域名，全程免重复登录。")
                            .font(.subheadline)
                            .foregroundStyle(.secondary)
                            .fixedSize(horizontal: false, vertical: true)
                    }

                    VStack(spacing: 16) {
                        Button {
                            showScanner = true
                        } label: {
                            HStack(spacing: 8) {
                                Spacer()
                                Image(systemName: "qrcode.viewfinder")
                                    .font(.system(size: 18, weight: .semibold))
                                Text("扫描电脑端二维码（推荐）")
                                    .font(.headline)
                                Spacer()
                            }
                            .padding(.vertical, 14)
                        }
                        .buttonStyle(.borderedProminent)
                        .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))

                        HStack(spacing: 10) {
                            Rectangle()
                                .fill(Color.white.opacity(0.1))
                                .frame(height: 1)
                            Text("或手动输入地址")
                                .font(.caption)
                                .foregroundStyle(.secondary)
                            Rectangle()
                                .fill(Color.white.opacity(0.1))
                                .frame(height: 1)
                        }
                        .padding(.vertical, 2)

                        VStack(alignment: .leading, spacing: 6) {
                            Text("公网访问地址")
                                .font(.footnote.weight(.semibold))
                                .foregroundStyle(.white.opacity(0.85))
                            TextField("例如：https://mac.example.com:8444", text: $publicInput)
                                .textInputAutocapitalization(.never)
                                .autocorrectionDisabled()
                                .keyboardType(.URL)
                                .padding(13)
                                .background(Color.white.opacity(0.06))
                                .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
                                .foregroundStyle(.white)
                        }

                        VStack(alignment: .leading, spacing: 6) {
                            Text("局域网地址（选填，连接后也会自动同步）")
                                .font(.footnote.weight(.semibold))
                                .foregroundStyle(.white.opacity(0.85))
                            TextField("例如：http://192.168.3.21:8765", text: $lanInput)
                                .textInputAutocapitalization(.never)
                                .autocorrectionDisabled()
                                .keyboardType(.URL)
                                .padding(13)
                                .background(Color.white.opacity(0.06))
                                .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
                                .foregroundStyle(.white)
                        }

                        if let validationError {
                            Text(validationError)
                                .font(.footnote)
                                .foregroundStyle(.red)
                                .frame(maxWidth: .infinity, alignment: .leading)
                        }

                        Button(action: submit) {
                            HStack {
                                Spacer()
                                Text("手动连接")
                                    .font(.subheadline.weight(.semibold))
                                Spacer()
                            }
                            .padding(.vertical, 12)
                        }
                        .buttonStyle(.bordered)
                        .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
                    }
                    .padding(18)
                    .background(cardColor)
                    .clipShape(RoundedRectangle(cornerRadius: 18, style: .continuous))
                    .overlay(
                        RoundedRectangle(cornerRadius: 18, style: .continuous)
                            .stroke(Color.white.opacity(0.08), lineWidth: 1)
                    )
                }
                .padding(.horizontal, 20)
            }
        }
        .preferredColorScheme(.dark)
        .sheet(isPresented: $showScanner) {
            QRScannerSheet { code in
                if let err = viewModel.handleScannedQR(code) {
                    validationError = err
                }
            }
        }
    }

    private func submit() {
        let pub = publicInput.trimmingCharacters(in: .whitespacesAndNewlines)
        let lan = lanInput.trimmingCharacters(in: .whitespacesAndNewlines)
        guard ServerConfig.normalizeOrigin(pub) != nil || ServerConfig.normalizeOrigin(lan) != nil else {
            validationError = "请至少填写一个有效的公网域名或局域网地址"
            return
        }
        validationError = nil
        viewModel.saveInitialSetup(publicRaw: pub, lanRaw: lan)
    }
}
