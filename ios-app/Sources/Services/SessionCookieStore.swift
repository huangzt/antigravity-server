import Foundation
import Security

/// Thread-safe Keychain-backed store for the active `agy_session` cookie value.
/// Shared by `LocalGateway` (to inject/update auth across LAN & public origins)
/// and `LiveActivityManager` (for background ActivityKit updates).
final class SessionCookieStore: @unchecked Sendable {
    static let shared = SessionCookieStore()

    private static let service = "com.antigravity.mobile.session"
    private static let account = "agy_session_v1"

    private let lock = NSLock()
    private var loaded = false
    private var cachedValue: String?

    private init() {}

    func save(_ value: String) {
        let trimmed = value.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty, let data = trimmed.data(using: .utf8) else {
            delete()
            return
        }

        lock.withLock {
            cachedValue = trimmed
            loaded = true
        }

        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: Self.service,
            kSecAttrAccount as String: Self.account,
        ]
        SecItemDelete(query as CFDictionary)
        var attrs = query
        attrs[kSecValueData as String] = data
        // Readable even when the device is locked and woken in background by Push-to-Start.
        attrs[kSecAttrAccessible as String] = kSecAttrAccessibleAfterFirstUnlock
        SecItemAdd(attrs as CFDictionary, nil)
    }

    func load() -> String? {
        let cached: (Bool, String?) = lock.withLock { (loaded, cachedValue) }
        if cached.0 {
            return cached.1
        }

        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: Self.service,
            kSecAttrAccount as String: Self.account,
            kSecReturnData as String: true,
            kSecMatchLimit as String: kSecMatchLimitOne,
        ]
        var item: CFTypeRef?
        let status = SecItemCopyMatching(query as CFDictionary, &item)
        let str: String?
        if status == errSecSuccess,
           let data = item as? Data,
           let decoded = String(data: data, encoding: .utf8),
           !decoded.isEmpty {
            str = decoded
        } else {
            str = nil
        }

        return lock.withLock {
            if !loaded {
                cachedValue = str
                loaded = true
            }
            return cachedValue
        }
    }

    func delete() {
        lock.withLock {
            cachedValue = nil
            loaded = true
        }

        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: Self.service,
            kSecAttrAccount as String: Self.account,
        ]
        SecItemDelete(query as CFDictionary)
    }
}
