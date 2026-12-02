import ActivityKit
import Foundation
import SwiftUI
import WidgetKit

private let overflowSummaryCascadeID = "__agy_overflow_summary__"

struct AgentActivityWidget: Widget {
    private func deepLinkURL(for attributes: AgentActivityAttributes) -> URL? {
        let cid = attributes.cascadeId.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cid.isEmpty, !cid.hasPrefix("la-test-"), cid != overflowSummaryCascadeID else {
            return URL(string: "antigravity://home")
        }
        return URL(string: "antigravity://c/\(cid)")
    }

    var body: some WidgetConfiguration {
        ActivityConfiguration(for: AgentActivityAttributes.self) { context in
            AgentLockScreenView(context: context)
                .widgetURL(deepLinkURL(for: context.attributes))
        } dynamicIsland: { context in
            DynamicIsland {
                DynamicIslandExpandedRegion(.leading) {
                    HStack(spacing: 8) {
                        islandLeadingIcon(context: context, size: 22)
                        Text(resolvedTitle(context: context))
                            .font(.system(size: 15, weight: .bold))
                            .foregroundColor(.white)
                            .lineLimit(1)
                    }
                    .padding(.leading, 4)
                }

                DynamicIslandExpandedRegion(.trailing) {
                    expandedTrailingBadge(context: context)
                }

                DynamicIslandExpandedRegion(.bottom) {
                    AgentExpandedBottomView(context: context)
                }
            } compactLeading: {
                islandLeadingIcon(context: context, size: 18)
            } compactTrailing: {
                compactTrailingView(context: context)
            } minimal: {
                islandLeadingIcon(context: context, size: 17)
            }
            .widgetURL(deepLinkURL(for: context.attributes))
        }
    }

    @ViewBuilder
    private func islandLeadingIcon(context: ActivityViewContext<AgentActivityAttributes>, size: CGFloat) -> some View {
        if context.state.hasPendingAction {
            Image(systemName: "exclamationmark.circle.fill")
                .font(.system(size: size, weight: .semibold))
                .foregroundColor(.orange)
        } else if context.state.status == "COMPLETED" {
            Image(systemName: "checkmark.circle.fill")
                .font(.system(size: size, weight: .semibold))
                .foregroundColor(.green)
        } else if context.state.status == "FAILED" {
            Image(systemName: "xmark.circle.fill")
                .font(.system(size: size, weight: .semibold))
                .foregroundColor(.red)
        } else if context.state.status == "CANCELLED" {
            Image(systemName: "stop.circle.fill")
                .font(.system(size: size, weight: .semibold))
                .foregroundColor(.secondary)
        } else {
            Image("AppLogo")
                .resizable()
                .aspectRatio(contentMode: .fill)
                .frame(width: size, height: size)
                .clipShape(RoundedRectangle(cornerRadius: size * 0.28, style: .continuous))
        }
    }

    @ViewBuilder
    private func compactTrailingView(context: ActivityViewContext<AgentActivityAttributes>) -> some View {
        let isSummary = context.attributes.cascadeId == overflowSummaryCascadeID
        if context.state.hasPendingAction {
            Text("待确认")
                .font(.system(size: 12.5, weight: .bold))
                .foregroundColor(.orange)
        } else if isSummary {
            Text("+\(String(context.state.stepCount)) 对话")
                .font(.system(size: 12, weight: .bold, design: .rounded))
                .foregroundColor(Color(red: 0.45, green: 0.84, blue: 1.0))
        } else if context.state.status == "COMPLETED" {
            Text("已完成")
                .font(.system(size: 12.5, weight: .bold))
                .foregroundColor(.green)
        } else if context.state.status == "FAILED" {
            Text("出错")
                .font(.system(size: 12.5, weight: .bold))
                .foregroundColor(.red)
        } else if context.state.status == "CANCELLED" {
            Text("已停止")
                .font(.system(size: 12.5, weight: .semibold))
                .foregroundColor(.secondary)
        } else if context.state.runningTaskCount > 0 {
            HStack(spacing: 3) {
                Image(systemName: "terminal.fill")
                    .font(.system(size: 10))
                Text("\(String(context.state.runningTaskCount)) 任务")
                    .font(.system(size: 12, weight: .bold))
            }
            .foregroundColor(Color(red: 0.35, green: 0.88, blue: 1.0))
        } else {
            Text("第 \(String(context.state.stepCount)) 步")
                .font(.system(size: 12.5, weight: .semibold, design: .rounded))
                .foregroundColor(.white)
        }
    }

    @ViewBuilder
    private func expandedTrailingBadge(context: ActivityViewContext<AgentActivityAttributes>) -> some View {
        let isSummary = context.attributes.cascadeId == overflowSummaryCascadeID
        if context.state.hasPendingAction {
            Text("待审批")
                .font(.system(size: 11, weight: .bold))
                .foregroundColor(.orange)
                .padding(.horizontal, 8)
                .padding(.vertical, 3)
                .background(Color.orange.opacity(0.22))
                .clipShape(Capsule())
        } else if isSummary {
            Text("后台汇总")
                .font(.system(size: 11, weight: .bold))
                .foregroundColor(Color(red: 0.45, green: 0.84, blue: 1.0))
                .padding(.horizontal, 8)
                .padding(.vertical, 3)
                .background(Color.cyan.opacity(0.22))
                .clipShape(Capsule())
        } else if context.state.status == "COMPLETED" {
            Text("已完成")
                .font(.system(size: 11, weight: .bold))
                .foregroundColor(.green)
                .padding(.horizontal, 8)
                .padding(.vertical, 3)
                .background(Color.green.opacity(0.22))
                .clipShape(Capsule())
        } else if context.state.status == "FAILED" {
            Text("执行出错")
                .font(.system(size: 11, weight: .bold))
                .foregroundColor(.red)
                .padding(.horizontal, 8)
                .padding(.vertical, 3)
                .background(Color.red.opacity(0.22))
                .clipShape(Capsule())
        } else if context.state.status == "CANCELLED" {
            Text("已停止")
                .font(.system(size: 11, weight: .bold))
                .foregroundColor(.secondary)
                .padding(.horizontal, 8)
                .padding(.vertical, 3)
                .background(Color.white.opacity(0.14))
                .clipShape(Capsule())
        } else if context.state.runningTaskCount > 0 {
            Text("\(String(context.state.runningTaskCount)) 任务运行中")
                .font(.system(size: 11, weight: .bold))
                .foregroundColor(Color(red: 0.35, green: 0.88, blue: 1.0))
                .padding(.horizontal, 8)
                .padding(.vertical, 3)
                .background(Color.cyan.opacity(0.22))
                .clipShape(Capsule())
        } else {
            Text("执行中")
                .font(.system(size: 11, weight: .bold))
                .foregroundColor(Color(red: 0.62, green: 0.78, blue: 1.0))
                .padding(.horizontal, 8)
                .padding(.vertical, 3)
                .background(Color.indigo.opacity(0.32))
                .clipShape(Capsule())
        }
    }
}

private struct AgentExpandedBottomView: View {
    let context: ActivityViewContext<AgentActivityAttributes>

    private var isSummary: Bool {
        context.attributes.cascadeId == overflowSummaryCascadeID
    }

    private var isTerminal: Bool {
        let st = context.state.status
        return st == "COMPLETED" || st == "FAILED" || st == "CANCELLED"
    }

    private var hasRunningTaskChip: Bool {
        !isSummary && !isTerminal && !context.state.hasPendingAction &&
            (context.state.runningTaskCount > 0 || !(context.state.activeTaskCommand ?? "").isEmpty)
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack {
                Text(isSummary ? "后台并发运行中" : "当前第 \(String(context.state.stepCount)) 步")
                    .font(.system(size: 11.5, weight: .bold, design: .monospaced))
                    .foregroundColor(Color(red: 0.48, green: 0.78, blue: 1.0))
                    .fixedSize(horizontal: true, vertical: false)
                Spacer(minLength: 8)
                timestampLabel(state: context.state, color: .secondary)
                    .multilineTextAlignment(.trailing)
            }

            // In expanded Dynamic Island, show running command chip OR latestAction exclusively
            // so the compact vertical budget never clips on smaller Pro screens.
            if hasRunningTaskChip {
                HStack(spacing: 6) {
                    Image(systemName: "terminal.fill")
                        .font(.system(size: 10.5))
                        .foregroundColor(.cyan)
                    if let cmd = context.state.activeTaskCommand, !cmd.isEmpty {
                        Text(redactSensitiveAction(cmd))
                            .font(.system(size: 11.5, weight: .medium, design: .monospaced))
                            .foregroundColor(.cyan.opacity(0.95))
                            .lineLimit(1)
                    } else {
                        Text(context.state.activeTaskTitle ?? "后台任务运行中")
                            .font(.system(size: 11.5, weight: .medium))
                            .foregroundColor(.white)
                            .lineLimit(1)
                    }
                    Spacer(minLength: 4)
                    if context.state.runningTaskCount > 1 {
                        Text("+\(String(context.state.runningTaskCount - 1))")
                            .font(.system(size: 9.5, weight: .bold, design: .monospaced))
                            .foregroundColor(.secondary)
                    }
                }
                .padding(.horizontal, 8)
                .padding(.vertical, 5)
                .background(Color.white.opacity(0.10))
                .clipShape(RoundedRectangle(cornerRadius: 6, style: .continuous))
            } else {
                HStack(alignment: .top, spacing: 6) {
                    let safeAction = redactSensitiveAction(context.state.latestAction)
                    let iconInfo = dynamicActionIcon(for: safeAction, hasPendingAction: context.state.hasPendingAction, status: context.state.status)
                    Image(systemName: iconInfo.name)
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundColor(iconInfo.color)
                        .padding(.top, 1.5)

                    Text(renderMarkdownText(safeAction, defaultColor: Color.white.opacity(0.92), isDark: true))
                        .font(.system(size: 13, weight: .medium))
                        .lineLimit(2)
                        .lineSpacing(2)
                }
                .padding(.vertical, 1)
            }

            if context.state.hasPendingAction {
                HStack(spacing: 5) {
                    Image(systemName: "arrow.up.forward.app")
                        .font(.system(size: 10.5, weight: .semibold))
                    Text("轻点进入 App 查看并确认")
                        .font(.system(size: 11.5, weight: .semibold))
                }
                .foregroundColor(.orange)
                .frame(maxWidth: .infinity)
                .padding(.vertical, 5)
                .background(Color.orange.opacity(0.18))
                .clipShape(Capsule())
                .padding(.top, 2)
            }
        }
        .padding(.horizontal, 4)
        .padding(.top, 4)
    }
}

private struct AgentLockScreenView: View {
    let context: ActivityViewContext<AgentActivityAttributes>
    @Environment(\.isLuminanceReduced) private var isLuminanceReduced

    private var isSummary: Bool {
        context.attributes.cascadeId == overflowSummaryCascadeID
    }

    private var isTerminal: Bool {
        let st = context.state.status
        return st == "COMPLETED" || st == "FAILED" || st == "CANCELLED"
    }

    private var hasRunningTaskChip: Bool {
        !isSummary && !isTerminal && !context.state.hasPendingAction &&
            (context.state.runningTaskCount > 0 || !(context.state.activeTaskCommand ?? "").isEmpty)
    }

    // Use a unified frosted-dark Lock Screen palette independent of @Environment(\.colorScheme).
    // On iOS 18+/26, branching .activityBackgroundTint on colorScheme can desync from the view
    // body's colorScheme during Lock Screen snapshot archiving in Light Mode (white tint + white text).
    private let titleColor = Color(red: 0.98, green: 0.98, blue: 1.0)
    private let actionTextColor = Color(red: 0.91, green: 0.93, blue: 0.96)
    private let accentColor = Color(red: 0.54, green: 0.74, blue: 1.0)
    private let secondaryTextColor = Color(red: 0.68, green: 0.72, blue: 0.78)

    var body: some View {
        HStack(alignment: .center, spacing: 10) {
            brandAvatar

            VStack(alignment: .leading, spacing: 5) {
                HStack(alignment: .center, spacing: 8) {
                    Text(resolvedTitle(context: context))
                        .font(.system(size: 15.5, weight: .bold))
                        .foregroundColor(titleColor)
                        .lineLimit(1)

                    Spacer(minLength: 6)

                    statusBadge
                }

                if hasRunningTaskChip {
                    runningTaskChip
                }

                HStack(alignment: .top, spacing: 5.5) {
                    let safeAction = redactSensitiveAction(context.state.latestAction)
                    let iconInfo = isSummary && !context.state.hasPendingAction
                        ? (name: "square.stack.3d.up.fill", color: Color(red: 0.45, green: 0.84, blue: 1.0))
                        : dynamicActionIcon(for: safeAction, hasPendingAction: context.state.hasPendingAction, status: context.state.status)
                    Image(systemName: iconInfo.name)
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundColor(iconInfo.color)
                        .padding(.top, 2)

                    Text(renderMarkdownText(safeAction, defaultColor: actionTextColor, isDark: true))
                        .font(.system(size: 13, weight: .medium))
                        .lineLimit(hasRunningTaskChip ? 1 : 2)
                        .lineSpacing(1.5)
                }

                HStack(spacing: 6) {
                    Text(isSummary ? "轻点查看全部" : "第 \(String(context.state.stepCount)) 步")
                        .font(.system(size: 11.5, weight: .semibold, design: .rounded))
                        .foregroundColor(accentColor)
                        .lineLimit(1)
                        .fixedSize(horizontal: true, vertical: false)

                    Text("·")
                        .font(.system(size: 11.5))
                        .foregroundColor(secondaryTextColor)

                    timestampLabel(state: context.state, color: secondaryTextColor)

                    if context.state.runningTaskCount > 0 && !isTerminal {
                        Text("·")
                            .font(.system(size: 11.5))
                            .foregroundColor(secondaryTextColor)
                        Text("\(String(context.state.runningTaskCount)) 个任务")
                            .font(.system(size: 11.5, weight: .medium))
                            .foregroundColor(secondaryTextColor)
                            .lineLimit(1)
                            .fixedSize(horizontal: true, vertical: false)
                    }

                    Spacer(minLength: 4)

                    if context.state.hasPendingAction {
                        HStack(spacing: 3) {
                            Image(systemName: "arrow.up.forward.app")
                                .font(.system(size: 9.5, weight: .semibold))
                            Text("去确认")
                                .font(.system(size: 10.5, weight: .bold))
                                .lineLimit(1)
                        }
                        .fixedSize(horizontal: true, vertical: false)
                        .foregroundColor(.orange)
                        .padding(.horizontal, 9)
                        .padding(.vertical, 3.5)
                        .background(Color.orange.opacity(0.22))
                        .clipShape(Capsule())
                    }
                }
            }
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 12)
        // Fixed translucent dark glass tint that never desyncs into white-on-white in Light Mode.
        .activityBackgroundTint(
            Color(red: 0.11, green: 0.13, blue: 0.18).opacity(isLuminanceReduced ? 0.52 : 0.76)
        )
        .activitySystemActionForegroundColor(.white)
    }

    @ViewBuilder
    private var brandAvatar: some View {
        // Match iOS standard Lock Screen notification app icon size (38x38pt, ~22.37% continuous radius).
        Image("AppLogo")
            .resizable()
            .aspectRatio(contentMode: .fill)
            .frame(width: 38, height: 38)
            .clipShape(RoundedRectangle(cornerRadius: 8.5, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: 8.5, style: .continuous)
                    .stroke(Color.white.opacity(isLuminanceReduced ? 0.08 : 0.16), lineWidth: 0.5)
            )
    }

    @ViewBuilder
    private var runningTaskChip: some View {
        HStack(spacing: 5) {
            Image(systemName: "terminal.fill")
                .font(.system(size: 9.5, weight: .semibold))
                .foregroundColor(Color(red: 0.25, green: 0.84, blue: 1.0))

            if let cmd = context.state.activeTaskCommand, !cmd.isEmpty {
                Text(redactSensitiveAction(cmd))
                    .font(.system(size: 11, weight: .medium, design: .monospaced))
                    .foregroundColor(titleColor)
                    .lineLimit(1)
            } else {
                Text(context.state.activeTaskTitle ?? "后台任务运行中")
                    .font(.system(size: 11, weight: .medium))
                    .foregroundColor(titleColor)
                    .lineLimit(1)
            }

            Spacer(minLength: 4)

            if context.state.runningTaskCount > 1 {
                Text("+\(String(context.state.runningTaskCount - 1))")
                    .font(.system(size: 9, weight: .bold, design: .monospaced))
                    .foregroundColor(secondaryTextColor)
            }

            Text("运行中")
                .font(.system(size: 9, weight: .bold))
                .foregroundColor(Color(red: 0.25, green: 0.84, blue: 1.0))
                .padding(.horizontal, 5)
                .padding(.vertical, 1.5)
                .background(Color.cyan.opacity(0.18))
                .clipShape(Capsule())
        }
        .padding(.horizontal, 8)
        .padding(.vertical, 4)
        .background(Color.white.opacity(0.09))
        .overlay(
            RoundedRectangle(cornerRadius: 7, style: .continuous)
                .stroke(Color.white.opacity(0.10), lineWidth: 0.5)
        )
        .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
    }

    @ViewBuilder
    private var statusBadge: some View {
        if context.state.hasPendingAction {
            Text("待审批")
                .font(.system(size: 11, weight: .bold))
                .foregroundColor(Color(red: 1.0, green: 0.72, blue: 0.40))
                .padding(.horizontal, 8)
                .padding(.vertical, 3)
                .background(Color.orange.opacity(0.22))
                .clipShape(Capsule())
        } else if isSummary {
            Text("汇总")
                .font(.system(size: 11, weight: .bold))
                .foregroundColor(Color(red: 0.45, green: 0.84, blue: 1.0))
                .padding(.horizontal, 8)
                .padding(.vertical, 3)
                .background(Color.cyan.opacity(0.22))
                .clipShape(Capsule())
        } else if context.state.status == "COMPLETED" {
            Text("已完成")
                .font(.system(size: 11, weight: .bold))
                .foregroundColor(Color(red: 0.45, green: 0.90, blue: 0.55))
                .padding(.horizontal, 8)
                .padding(.vertical, 3)
                .background(Color.green.opacity(0.22))
                .clipShape(Capsule())
        } else if context.state.status == "FAILED" {
            Text("执行出错")
                .font(.system(size: 11, weight: .bold))
                .foregroundColor(Color(red: 1.0, green: 0.52, blue: 0.52))
                .padding(.horizontal, 8)
                .padding(.vertical, 3)
                .background(Color.red.opacity(0.22))
                .clipShape(Capsule())
        } else if context.state.status == "CANCELLED" {
            Text("已停止")
                .font(.system(size: 11, weight: .bold))
                .foregroundColor(secondaryTextColor)
                .padding(.horizontal, 8)
                .padding(.vertical, 3)
                .background(Color.white.opacity(0.10))
                .clipShape(Capsule())
        } else {
            Text("执行中")
                .font(.system(size: 11, weight: .bold))
                .foregroundColor(Color(red: 0.66, green: 0.80, blue: 1.0))
                .padding(.horizontal, 8)
                .padding(.vertical, 3)
                .background(Color.blue.opacity(0.24))
                .clipShape(Capsule())
        }
    }
}

// MARK: - Helpers

@ViewBuilder
private func timestampLabel(state: AgentActivityAttributes.ContentState, color: Color) -> some View {
    if state.status == "COMPLETED" {
        HStack(spacing: 3) {
            Text(state.lastUpdated, style: .time)
            Text("完成")
        }
        .font(.system(size: 11.5))
        .foregroundColor(color)
        .lineLimit(1)
    } else if state.status == "FAILED" {
        HStack(spacing: 3) {
            Text(state.lastUpdated, style: .time)
            Text("出错")
        }
        .font(.system(size: 11.5))
        .foregroundColor(color)
        .lineLimit(1)
    } else if state.status == "CANCELLED" {
        HStack(spacing: 3) {
            Text(state.lastUpdated, style: .time)
            Text("已停止")
        }
        .font(.system(size: 11.5))
        .foregroundColor(color)
        .lineLimit(1)
    } else {
        Text(state.startedAt ?? state.lastUpdated, style: .relative)
            .font(.system(size: 11.5))
            .foregroundColor(color)
            .lineLimit(1)
            .minimumScaleFactor(0.85)
    }
}

private func resolvedTitle(context: ActivityViewContext<AgentActivityAttributes>) -> String {
    let dynamicTitle = context.state.conversationTitle.trimmingCharacters(in: .whitespacesAndNewlines)
    if !dynamicTitle.isEmpty {
        return dynamicTitle
    }
    let attrTitle = context.attributes.conversationTitle.trimmingCharacters(in: .whitespacesAndNewlines)
    if !attrTitle.isEmpty {
        return attrTitle
    }
    return "Antigravity Agent"
}

private func redactSensitiveAction(_ raw: String) -> String {
    var out = raw
    let patterns: [(String, String)] = [
        (#"(?i)(Bearer\s+)[A-Za-z0-9._\-~+/=]+"#, "$1[已隐藏]"),
        (#"(?i)((?:token|api[_-]?key|password|passwd|secret|auth_token|authorization)[=:]\s*)[^\s&"']+"#, "$1[已隐藏]"),
        (#"(?i)(--(?:password|passwd|token|secret|api-key)[=\s]+)[^\s"']+"#, "$1[已隐藏]"),
    ]
    for (pat, repl) in patterns {
        if let regex = try? NSRegularExpression(pattern: pat) {
            let range = NSRange(out.startIndex..<out.endIndex, in: out)
            out = regex.stringByReplacingMatches(in: out, options: [], range: range, withTemplate: repl)
        }
    }
    return out
}

private func dynamicActionIcon(for text: String, hasPendingAction: Bool, status: String) -> (name: String, color: Color) {
    if hasPendingAction {
        return ("exclamationmark.circle.fill", .orange)
    }
    if status == "FAILED" {
        return ("xmark.circle.fill", .red)
    }
    if status == "COMPLETED" {
        return ("checkmark.circle.fill", Color(red: 0.25, green: 0.85, blue: 0.45))
    }
    if status == "CANCELLED" {
        return ("stop.circle.fill", .secondary)
    }
    let lower = text.lowercased()
    if lower.contains("build") || lower.contains("compile") || lower.contains("git") || text.contains("命令") || text.contains("编译") || text.contains("终端") {
        return ("terminal.fill", Color(red: 0.35, green: 0.78, blue: 1.0))
    }
    if text.contains("阅读") || text.contains("修改") || text.contains("源码") {
        return ("doc.text.fill", Color(red: 0.54, green: 0.76, blue: 1.0))
    }
    if text.contains("检索") || text.contains("搜索") || text.contains("网址") || lower.contains("http") {
        return ("magnifyingglass", Color(red: 0.42, green: 0.82, blue: 1.0))
    }
    return ("sparkles", Color(red: 0.48, green: 0.72, blue: 1.0))
}

private func autoCloseInlineMarkdown(_ text: String) -> String {
    var result = text
    let codeCount = result.components(separatedBy: "`").count - 1
    if codeCount % 2 != 0 {
        result += "`"
    }
    // Strip inline code spans before counting bold/strikethrough delimiters so shell globs inside `...` are ignored.
    let outsideCode = result.replacingOccurrences(of: #"`[^`]*`"#, with: "", options: .regularExpression)
    if (outsideCode.components(separatedBy: "**").count - 1) % 2 != 0 {
        result += "**"
    }
    if (outsideCode.components(separatedBy: "~~").count - 1) % 2 != 0 {
        result += "~~"
    }
    return result
}

private func renderMarkdownText(_ rawText: String, defaultColor: Color, isDark: Bool) -> AttributedString {
    let trimmed = rawText.trimmingCharacters(in: .whitespacesAndNewlines)
    guard !trimmed.isEmpty else {
        return AttributedString("")
    }
    var cleaned = trimmed
    cleaned = cleaned.replacingOccurrences(of: #"(?m)^#{1,6}\s+"#, with: "", options: .regularExpression)
    cleaned = cleaned.replacingOccurrences(of: #"(?m)^>\s+"#, with: "", options: .regularExpression)
    cleaned = cleaned.replacingOccurrences(of: #"(?m)^[-*+]\s+"#, with: "", options: .regularExpression)
    cleaned = cleaned.replacingOccurrences(of: #"\[([^\]]+)\]\([^)]+\)"#, with: "$1", options: .regularExpression)
    cleaned = cleaned.replacingOccurrences(of: "**", with: "")
    cleaned = cleaned.replacingOccurrences(of: "__", with: "")
    cleaned = cleaned.replacingOccurrences(of: "~~", with: "")
    cleaned = autoCloseInlineMarkdown(cleaned)

    var options = AttributedString.MarkdownParsingOptions()
    options.interpretedSyntax = .inlineOnlyPreservingWhitespace
    guard var attr = try? AttributedString(markdown: cleaned, options: options) else {
        var fallback = AttributedString(cleaned)
        fallback.foregroundColor = defaultColor
        return fallback
    }
    let codeBgColor = isDark ? Color(white: 0.22) : Color(red: 0.92, green: 0.93, blue: 0.96)
    let codeFgColor = isDark ? Color(red: 1.0, green: 0.82, blue: 0.45) : Color(red: 0.75, green: 0.40, blue: 0.05)
    let boldFgColor = isDark ? Color(red: 0.98, green: 0.98, blue: 1.0) : Color(red: 0.05, green: 0.06, blue: 0.08)

    for run in attr.runs {
        let range = run.range
        // Always set defaultColor first so italic/strikethrough runs remain legible on Dynamic Island's dark background in Light Mode.
        attr[range].foregroundColor = defaultColor
        if let intent = run.inlinePresentationIntent {
            if intent.contains(.code) {
                attr[range].foregroundColor = codeFgColor
                attr[range].backgroundColor = codeBgColor
                attr[range].font = .system(size: 12.5, weight: .medium, design: .monospaced)
            } else if intent.contains(.stronglyEmphasized) {
                attr[range].foregroundColor = boldFgColor
                attr[range].font = .system(size: 13, weight: .bold)
            } else if intent.contains(.emphasized) {
                attr[range].font = .system(size: 13).italic()
            }
        }
    }
    return attr
}
