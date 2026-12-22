import UIKit
import UserNotifications

@MainActor
final class PushCoordinator: ObservableObject {
    static let shared = PushCoordinator()

    @Published var deviceTokenHex: String?
    @Published var authorizationStatus: UNAuthorizationStatus = .notDetermined
    @Published var registrationError: String?
    @Published var pendingDeepLinkPath: String?
    @Published var serverAPNSConfigured: Bool?

    private lazy var resolvedIsSandbox: Bool = Self.detectAPNSSandbox()

    var isSandbox: Bool {
        resolvedIsSandbox
    }

    private static func detectAPNSSandbox() -> Bool {
        if let url = Bundle.main.url(forResource: "embedded", withExtension: "mobileprovision"),
           let data = try? Data(contentsOf: url),
           let start = data.range(of: Data("<plist".utf8))?.lowerBound,
           let endRange = data.range(of: Data("</plist>".utf8), in: start..<data.endIndex),
           let plist = try? PropertyListSerialization.propertyList(
               from: data[start..<endRange.upperBound],
               options: [],
               format: nil
           ) as? [String: Any],
           let entitlements = plist["Entitlements"] as? [String: Any],
           let apsEnv = (entitlements["aps-environment"] as? String)?
               .trimmingCharacters(in: .whitespacesAndNewlines)
               .lowercased() {
            if apsEnv == "development" {
                return true
            }
            if apsEnv == "production" {
                return false
            }
        }
        // Fallback when embedded.mobileprovision is absent (Simulator, TestFlight, App Store).
        #if DEBUG
        return true
        #else
        return false
        #endif
    }

    func refreshAuthorizationStatus() {
        UNUserNotificationCenter.current().getNotificationSettings { settings in
            let status = settings.authorizationStatus
            Task { @MainActor in
                self.authorizationStatus = status
            }
        }
    }

    func requestPermissionAndRegister() {
        UNUserNotificationCenter.current().requestAuthorization(options: [.alert, .sound, .badge]) { granted, error in
            Task { @MainActor in
                if let error {
                    self.registrationError = error.localizedDescription
                }
                self.refreshAuthorizationStatus()
                if granted {
                    UIApplication.shared.registerForRemoteNotifications()
                }
            }
        }
    }

    func clearBadge() {
        Task {
            try? await UNUserNotificationCenter.current().setBadgeCount(0)
        }
    }

    func consumeDeepLinkPath() -> String? {
        let p = pendingDeepLinkPath
        pendingDeepLinkPath = nil
        return p
    }
}

final class AppDelegate: NSObject, UIApplicationDelegate, UNUserNotificationCenterDelegate {
    func application(
        _ application: UIApplication,
        didFinishLaunchingWithOptions launchOptions: [UIApplication.LaunchOptionsKey: Any]? = nil
    ) -> Bool {
        // Generous persistent memory + disk HTTP cache so JS/CSS/fonts reuse
        // ETag / Cache-Control cleanly across cold launches with minimal flash.
        URLCache.shared = URLCache(
            memoryCapacity: 64 * 1024 * 1024,
            diskCapacity: 256 * 1024 * 1024,
            diskPath: "agy_webview_cache"
        )
        UNUserNotificationCenter.current().delegate = self
        Task { @MainActor in
            PushCoordinator.shared.refreshAuthorizationStatus()
            PushCoordinator.shared.requestPermissionAndRegister()
            PushCoordinator.shared.clearBadge()
            LiveActivityManager.shared.startObserving()
        }
        return true
    }

    func application(
        _ application: UIApplication,
        didRegisterForRemoteNotificationsWithDeviceToken deviceToken: Data
    ) {
        let hex = deviceToken.map { String(format: "%02x", $0) }.joined()
        Task { @MainActor in
            PushCoordinator.shared.deviceTokenHex = hex
            PushCoordinator.shared.registrationError = nil
        }
    }

    func application(
        _ application: UIApplication,
        didFailToRegisterForRemoteNotificationsWithError error: Error
    ) {
        Task { @MainActor in
            PushCoordinator.shared.registrationError = error.localizedDescription
        }
    }

    nonisolated func userNotificationCenter(
        _ center: UNUserNotificationCenter,
        willPresent notification: UNNotification,
        withCompletionHandler completionHandler: @escaping (UNNotificationPresentationOptions) -> Void
    ) {
        completionHandler([.banner, .sound])
    }

    nonisolated func userNotificationCenter(
        _ center: UNUserNotificationCenter,
        didReceive response: UNNotificationResponse,
        withCompletionHandler completionHandler: @escaping () -> Void
    ) {
        let userInfo = response.notification.request.content.userInfo
        if let rawURL = userInfo["url"] as? String {
            let trimmed = rawURL.trimmingCharacters(in: .whitespacesAndNewlines)
            if trimmed.hasPrefix("/"), !trimmed.hasPrefix("//"), !trimmed.hasPrefix("/__agy/") {
                Task { @MainActor in
                    PushCoordinator.shared.pendingDeepLinkPath = trimmed
                }
            }
        }
        completionHandler()
    }
}
