import Foundation
#if canImport(ActivityKit)
import ActivityKit

@available(iOS 16.2, *)
public struct AgentActivityAttributes: ActivityAttributes, Sendable {
    public struct ContentState: Codable, Hashable, Sendable {
        public var conversationTitle: String
        public var status: String // "RUNNING", "WAITING_APPROVAL", "COMPLETED", "FAILED", "CANCELLED"
        public var stepCount: Int
        public var latestAction: String
        public var runningTaskCount: Int
        public var activeTaskTitle: String?
        public var activeTaskCommand: String?
        public var hasPendingAction: Bool
        public var startedAt: Date?
        public var lastUpdated: Date

        enum CodingKeys: String, CodingKey {
            case conversationTitle
            case status
            case stepCount
            case latestAction
            case runningTaskCount
            case activeTaskTitle
            case activeTaskCommand
            case hasPendingAction
            case startedAt
            case lastUpdated
        }

        public init(
            conversationTitle: String = "",
            status: String,
            stepCount: Int,
            latestAction: String,
            runningTaskCount: Int = 0,
            activeTaskTitle: String? = nil,
            activeTaskCommand: String? = nil,
            hasPendingAction: Bool = false,
            startedAt: Date? = nil,
            lastUpdated: Date = Date()
        ) {
            self.conversationTitle = conversationTitle
            self.status = status
            self.stepCount = stepCount
            self.latestAction = latestAction
            self.runningTaskCount = runningTaskCount
            self.activeTaskTitle = activeTaskTitle
            self.activeTaskCommand = activeTaskCommand
            self.hasPendingAction = hasPendingAction
            self.startedAt = startedAt
            self.lastUpdated = lastUpdated
        }

        private static func decodeFlexibleDate(
            from container: KeyedDecodingContainer<CodingKeys>,
            forKey key: CodingKeys
        ) -> Date? {
            if let numericTs = try? container.decodeIfPresent(Double.self, forKey: key), numericTs > 0 {
                if numericTs > 1_000_000_000 {
                    return Date(timeIntervalSince1970: numericTs)
                }
                return Date(timeIntervalSinceReferenceDate: numericTs)
            }
            if let isoStr = try? container.decodeIfPresent(String.self, forKey: key),
               let parsed = ISO8601DateFormatter().date(from: isoStr) {
                return parsed
            }
            return nil
        }

        public init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: CodingKeys.self)
            conversationTitle = try c.decodeIfPresent(String.self, forKey: .conversationTitle) ?? ""
            status = try c.decodeIfPresent(String.self, forKey: .status) ?? "RUNNING"
            stepCount = try c.decodeIfPresent(Int.self, forKey: .stepCount) ?? 1
            latestAction = try c.decodeIfPresent(String.self, forKey: .latestAction) ?? "Agent 正在分析并处理任务…"
            runningTaskCount = try c.decodeIfPresent(Int.self, forKey: .runningTaskCount) ?? 0
            activeTaskTitle = try c.decodeIfPresent(String.self, forKey: .activeTaskTitle)
            activeTaskCommand = try c.decodeIfPresent(String.self, forKey: .activeTaskCommand)
            hasPendingAction = try c.decodeIfPresent(Bool.self, forKey: .hasPendingAction) ?? false
            startedAt = Self.decodeFlexibleDate(from: c, forKey: .startedAt)
            lastUpdated = Self.decodeFlexibleDate(from: c, forKey: .lastUpdated) ?? Date()
        }
    }

    public var conversationTitle: String
    public var cascadeId: String

    public init(conversationTitle: String, cascadeId: String) {
        self.conversationTitle = conversationTitle
        self.cascadeId = cascadeId
    }
}
#endif
