package webpush

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/AFSlayer/antigravity-server/internal/lsproc"
)

const (
	liveActivityStepWindow     = 64
	liveActivityMaxStreamBytes = 16 << 20 // streaming decoder safely skips oversized media blobs
)

type liveActivityStepSnapshot struct {
	LatestAction      string
	FinalReplySummary string
	RunningTaskCount  int
	ActiveTaskTitle   string
	ActiveTaskCommand string
	StartedAt         time.Time
}

type upstreamToolCall struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	ArgumentsJSON string `json:"argumentsJson"`
	ToolSummary   string `json:"toolSummary"`
}

type upstreamStep struct {
	Type     string `json:"type"`
	Status   string `json:"status"`
	Metadata struct {
		CreatedAt   string            `json:"createdAt"`
		StartedAt   string            `json:"startedAt"`
		ToolSummary string            `json:"toolSummary"`
		ToolAction  string            `json:"toolAction"`
		ToolCall    *upstreamToolCall `json:"toolCall"`
	} `json:"metadata"`
	ToolCall    *upstreamToolCall `json:"toolCall"`
	TaskDetails *struct {
		ID          string `json:"id"`
		Description string `json:"description"`
		IsDaemon    bool   `json:"isDaemon"`
	} `json:"taskDetails"`
	RunCommand *struct {
		CommandLine         string `json:"commandLine"`
		ProposedCommandLine string `json:"proposedCommandLine"`
		IsDaemon            bool   `json:"isDaemon"`
	} `json:"runCommand"`
	ViewFile *struct {
		AbsolutePathURI string `json:"absolutePathUri"`
	} `json:"viewFile"`
	GrepSearch *struct {
		Query string `json:"query"`
	} `json:"grepSearch"`
	CodeSearch *struct {
		Query string `json:"query"`
	} `json:"codeSearch"`
	Find *struct {
		Pattern string `json:"pattern"`
	} `json:"find"`
	ListDirectory *struct {
		DirectoryPathURI string `json:"directoryPathUri"`
	} `json:"listDirectory"`
	SearchWeb *struct {
		Query string `json:"query"`
	} `json:"searchWeb"`
	ReadURLContent *struct {
		URL string `json:"url"`
	} `json:"readUrlContent"`
	InvokeSubagent *struct {
		Subagents []struct {
			Role     string `json:"role"`
			TypeName string `json:"typeName"`
		} `json:"subagents"`
	} `json:"invokeSubagent"`
	McpTool *struct {
		ServerName string `json:"serverName"`
		ToolName   string `json:"toolName"`
	} `json:"mcpTool"`
	CodeAction *struct {
		ActionResult *struct {
			AbsoluteURI string `json:"absoluteUri"`
			Edit        *struct {
				AbsoluteURI string `json:"absoluteUri"`
			} `json:"edit"`
		} `json:"actionResult"`
		ActionSpec *struct {
			CreateFile *struct {
				Path *struct {
					AbsoluteURI string `json:"absoluteUri"`
				} `json:"path"`
			} `json:"createFile"`
			EditFile *struct {
				Path *struct {
					AbsoluteURI string `json:"absoluteUri"`
				} `json:"path"`
			} `json:"editFile"`
		} `json:"actionSpec"`
	} `json:"codeAction"`
	TaskBoundary *struct {
		TaskName   string `json:"taskName"`
		TaskStatus string `json:"taskStatus"`
	} `json:"taskBoundary"`
	PlannerResponse *struct {
		Response    string `json:"response"`
		Thinking    string `json:"thinking"`
		RawThinking string `json:"rawThinking"`
	} `json:"plannerResponse"`
	Generic *struct {
		Name   string                     `json:"name"`
		Args   map[string]json.RawMessage `json:"args"`
		Result *struct {
			StepRenderInfo *struct {
				Title    string `json:"title"`
				Markdown string `json:"markdown"`
			} `json:"stepRenderInfo"`
		} `json:"result"`
	} `json:"generic"`
}

var (
	stepPlanLineRe    = regexp.MustCompile(`^\s*[-*]\s+\[([ >xX\-!])\]\s+(.+?)\s*$`)
	xmlTagBlockRe     = regexp.MustCompile(`(?s)<(?:SYSTEM_MESSAGE|USER_REQUEST|ADDITIONAL_METADATA|CONTEXT_SUMMARY)[^>]*>.*?</(?:SYSTEM_MESSAGE|USER_REQUEST|ADDITIONAL_METADATA|CONTEXT_SUMMARY)>`)
	markdownHeadingRe = regexp.MustCompile(`^[#>*\-\s]+`)
	markdownLinkRe    = regexp.MustCompile(`\[([^\]]+)\]\([^)]+\)`)
	markdownEmphRe    = regexp.MustCompile(`(?:^|[\s(（【「])\*([^*\n]+)\*(?:$|[\s)）】」，。！？、,:;])`)
	sensitiveBearerRe = regexp.MustCompile(`(?i)(Bearer\s+)[A-Za-z0-9._\-~+/=]+`)
	sensitiveKVRe     = regexp.MustCompile(`(?i)((?:token|api[_-]?key|password|passwd|secret|auth_token|access_key_secret|authorization)[=:]\s*)[^\s&"']+`)
	sensitiveFlagRe   = regexp.MustCompile(`(?i)(--(?:password|passwd|token|secret|api-key)[=\s]+)[^\s"']+`)
)

// sanitizePushText strips bearer tokens, passwords, and API secrets before
// any text leaves the local Mac for Apple APNs.
func sanitizePushText(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	s = sensitiveBearerRe.ReplaceAllString(s, "${1}[已隐藏]")
	s = sensitiveKVRe.ReplaceAllString(s, "${1}[已隐藏]")
	s = sensitiveFlagRe.ReplaceAllString(s, "${1}[已隐藏]")
	return s
}

// fetchLiveActivityDetail pulls the trailing ~64 steps from the local language_server
// using PROD_UI verbosity and a streaming JSON decoder so oversized blobs never
// break decoding, then extracts rich progress, running commands, and reply summary.
func (w *Watcher) fetchLiveActivityDetail(ctx context.Context, cascadeID string, stepCount int) liveActivityStepSnapshot {
	if w == nil || w.instance == nil || strings.TrimSpace(cascadeID) == "" {
		return liveActivityStepSnapshot{}
	}
	offset := stepCount - liveActivityStepWindow
	if offset < 0 {
		offset = 0
	}
	reqBody, err := json.Marshal(map[string]any{
		"cascadeId":           cascadeID,
		"stepOffset":          offset,
		"trajectoryVerbosity": "CLIENT_TRAJECTORY_VERBOSITY_PROD_UI",
	})
	if err != nil {
		return liveActivityStepSnapshot{}
	}

	reqCtx, cancel := context.WithTimeout(ctx, 1800*time.Millisecond)
	defer cancel()

	endpoint := fmt.Sprintf("%s/exa.language_server_pb.LanguageServerService/GetCascadeTrajectorySteps", w.instance.BaseURL())
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, endpoint, bytes.NewReader(reqBody))
	if err != nil {
		return liveActivityStepSnapshot{}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if w.instance.CSRFToken != "" {
		req.Header.Set(lsproc.CSRFHeader, w.instance.CSRFToken)
	}

	resp, err := w.streamClient.Do(req)
	if err != nil {
		return liveActivityStepSnapshot{}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return liveActivityStepSnapshot{}
	}

	steps, err := decodeUpstreamStepsStreaming(io.LimitReader(resp.Body, liveActivityMaxStreamBytes))
	if err != nil || len(steps) == 0 {
		return liveActivityStepSnapshot{}
	}
	return extractLiveActivitySnapshot(steps)
}

// decodeUpstreamStepsStreaming streams the top-level {"steps":[...]} array one
// element at a time so partial truncation or huge unrelated fields do not fail
// decoding of already-parsed steps.
func decodeUpstreamStepsStreaming(r io.Reader) ([]upstreamStep, error) {
	dec := json.NewDecoder(r)
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	delim, ok := tok.(json.Delim)
	if !ok || delim != '{' {
		return nil, fmt.Errorf("unexpected root token %v", tok)
	}
	var steps []upstreamStep
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return steps, err
		}
		key, _ := keyTok.(string)
		if key != "steps" {
			var skip json.RawMessage
			if err := dec.Decode(&skip); err != nil {
				return steps, err
			}
			continue
		}
		arrTok, err := dec.Token()
		if err != nil {
			return steps, err
		}
		if d, ok := arrTok.(json.Delim); !ok || d != '[' {
			return steps, nil
		}
		for dec.More() {
			var st upstreamStep
			if err := dec.Decode(&st); err != nil {
				return steps, nil
			}
			steps = append(steps, st)
		}
		_, _ = dec.Token() // closing ']'
		return steps, nil
	}
	return steps, nil
}

func extractLiveActivitySnapshot(steps []upstreamStep) liveActivityStepSnapshot {
	if len(steps) == 0 {
		return liveActivityStepSnapshot{}
	}

	// Only inspect the current (last) user turn if a USER_INPUT step exists in the window.
	start := 0
	foundUserInput := false
	var userInputTime time.Time
	for i := len(steps) - 1; i >= 0; i-- {
		if steps[i].Type == "CORTEX_STEP_TYPE_USER_INPUT" {
			foundUserInput = true
			userInputTime = parseStepTime(firstNonEmpty(steps[i].Metadata.StartedAt, steps[i].Metadata.CreatedAt))
			start = i + 1
			break
		}
	}
	turn := steps[start:]
	if len(turn) == 0 {
		if foundUserInput {
			// New turn just started with no agent steps yet: never fall back to the previous turn's stale data.
			return liveActivityStepSnapshot{StartedAt: userInputTime}
		}
		turn = steps
	}

	var (
		snap             liveActivityStepSnapshot
		activeFocus      string
		planDone         int
		planTotal        int
		planInProgress   string
		taskBoundaryText string
		latestToolText   string
		latestRespLine   string
		latestThinkLine  string
	)

	for _, s := range turn {
		if snap.StartedAt.IsZero() {
			if ts := parseStepTime(firstNonEmpty(s.Metadata.StartedAt, s.Metadata.CreatedAt)); !ts.IsZero() {
				snap.StartedAt = ts
			}
		}

		toolName := extractUpstreamToolName(s)

		if toolName == "update_steps" && s.Status != "CORTEX_STEP_STATUS_ERROR" {
			if done, total, current := parseUpstreamStepPlan(s); total > 0 {
				planDone, planTotal, planInProgress = done, total, current
			}
			continue
		}
		if toolName == "update_focus" && s.Status != "CORTEX_STEP_STATUS_ERROR" {
			if f := extractUpstreamFocus(s); f != "" {
				activeFocus = sanitizePushText(f)
			}
			continue
		}

		if isStepRunning(s.Status) && !isUpstreamDaemon(s) {
			if s.RunCommand != nil {
				cmd := sanitizePushText(firstNonEmpty(s.RunCommand.CommandLine, s.RunCommand.ProposedCommandLine))
				title := compactLine(sanitizePushText(firstNonEmpty(extractStepToolSummary(s), s.Metadata.ToolAction, "正在执行终端命令")), 44)
				snap.RunningTaskCount++
				if snap.ActiveTaskTitle == "" {
					snap.ActiveTaskTitle = title
					snap.ActiveTaskCommand = compactLine(cmd, 68)
				}
			} else if s.TaskDetails != nil {
				title := compactLine(sanitizePushText(firstNonEmpty(extractStepToolSummary(s), s.TaskDetails.Description, "正在执行后台任务")), 44)
				snap.RunningTaskCount++
				if snap.ActiveTaskTitle == "" {
					snap.ActiveTaskTitle = title
				}
			}
		}

		if s.TaskBoundary != nil {
			if txt := compactLine(sanitizePushText(firstNonEmpty(s.TaskBoundary.TaskStatus, s.TaskBoundary.TaskName)), 90); txt != "" {
				taskBoundaryText = txt
			}
		}

		if s.Type == "CORTEX_STEP_TYPE_PLANNER_RESPONSE" && s.PlannerResponse != nil {
			if line := firstCleanLine(s.PlannerResponse.Response, 96); line != "" {
				latestRespLine = sanitizePushText(line)
				snap.FinalReplySummary = latestRespLine
				// Mirror desktop: a visible assistant text response resets trailing focus.
				activeFocus = ""
			} else if line := firstCleanLine(firstNonEmpty(s.PlannerResponse.Thinking, s.PlannerResponse.RawThinking), 96); line != "" {
				latestThinkLine = sanitizePushText(line)
			}
			continue
		}

		if desc := describeUpstreamToolStep(s); desc != "" {
			latestToolText = sanitizePushText(desc)
		}
	}

	// Avoid duplicating the exact running command string in both the command chip and latestAction.
	if snap.ActiveTaskCommand != "" && strings.Contains(latestToolText, snap.ActiveTaskCommand) {
		latestToolText = ""
	}

	planPrefix := ""
	if planTotal > 0 {
		planPrefix = fmt.Sprintf("%d/%d", planDone, planTotal)
	}

	switch {
	case planPrefix != "" && activeFocus != "":
		snap.LatestAction = compactLine(planPrefix+" · "+activeFocus, 100)
	case activeFocus != "":
		snap.LatestAction = compactLine(activeFocus, 100)
	case planPrefix != "" && planInProgress != "":
		snap.LatestAction = compactLine(planPrefix+" · "+planInProgress, 100)
	case latestToolText != "":
		snap.LatestAction = compactLine(latestToolText, 100)
	case taskBoundaryText != "":
		snap.LatestAction = compactLine(taskBoundaryText, 100)
	case latestRespLine != "":
		snap.LatestAction = compactLine(latestRespLine, 100)
	case latestThinkLine != "":
		snap.LatestAction = compactLine("正在思考: "+latestThinkLine, 100)
	}
	return snap
}

func parseStepTime(raw string) time.Time {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}
	}
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t
	}
	return time.Time{}
}

func isStepRunning(status string) bool {
	switch status {
	case "CORTEX_STEP_STATUS_RUNNING", "CORTEX_STEP_STATUS_PENDING", "CORTEX_STEP_STATUS_GENERATING":
		return true
	default:
		return false
	}
}

func isUpstreamDaemon(s upstreamStep) bool {
	if (s.RunCommand != nil && s.RunCommand.IsDaemon) || (s.TaskDetails != nil && s.TaskDetails.IsDaemon) {
		return true
	}
	if argsJSON := extractStepArgsJSON(s); argsJSON != "" {
		var obj struct {
			IsDaemon   bool `json:"isDaemon"`
			IsDaemonUp bool `json:"IsDaemon"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &obj); err == nil && (obj.IsDaemon || obj.IsDaemonUp) {
			return true
		}
	}
	return false
}

func extractUpstreamToolName(s upstreamStep) string {
	if s.Metadata.ToolCall != nil && strings.TrimSpace(s.Metadata.ToolCall.Name) != "" {
		return strings.TrimSpace(s.Metadata.ToolCall.Name)
	}
	if s.ToolCall != nil && strings.TrimSpace(s.ToolCall.Name) != "" {
		return strings.TrimSpace(s.ToolCall.Name)
	}
	if s.Generic != nil && strings.TrimSpace(s.Generic.Name) != "" {
		return strings.TrimSpace(s.Generic.Name)
	}
	return ""
}

func extractStepArgsJSON(s upstreamStep) string {
	if s.Metadata.ToolCall != nil && strings.TrimSpace(s.Metadata.ToolCall.ArgumentsJSON) != "" {
		return strings.TrimSpace(s.Metadata.ToolCall.ArgumentsJSON)
	}
	if s.ToolCall != nil && strings.TrimSpace(s.ToolCall.ArgumentsJSON) != "" {
		return strings.TrimSpace(s.ToolCall.ArgumentsJSON)
	}
	return ""
}

func extractStepToolSummary(s upstreamStep) string {
	if strings.TrimSpace(s.Metadata.ToolSummary) != "" {
		return strings.TrimSpace(s.Metadata.ToolSummary)
	}
	if s.Metadata.ToolCall != nil && strings.TrimSpace(s.Metadata.ToolCall.ToolSummary) != "" {
		return strings.TrimSpace(s.Metadata.ToolCall.ToolSummary)
	}
	if s.ToolCall != nil && strings.TrimSpace(s.ToolCall.ToolSummary) != "" {
		return strings.TrimSpace(s.ToolCall.ToolSummary)
	}
	return ""
}

func extractUpstreamFocus(s upstreamStep) string {
	if s.Generic != nil && s.Generic.Result != nil && s.Generic.Result.StepRenderInfo != nil {
		if t := compactLine(s.Generic.Result.StepRenderInfo.Title, 90); t != "" {
			return t
		}
	}
	if s.Generic != nil && len(s.Generic.Args) > 0 {
		if raw, ok := s.Generic.Args["focus"]; ok {
			var str string
			if err := json.Unmarshal(raw, &str); err == nil {
				if t := compactLine(str, 90); t != "" {
					return t
				}
			}
		}
	}
	if argsJSON := extractStepArgsJSON(s); argsJSON != "" {
		var obj struct {
			Focus string `json:"focus"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &obj); err == nil {
			if t := compactLine(obj.Focus, 90); t != "" {
				return t
			}
		}
	}
	return ""
}

func parseUpstreamStepPlan(s upstreamStep) (done, total int, inProgress string) {
	if s.Generic != nil && s.Generic.Result != nil && s.Generic.Result.StepRenderInfo != nil {
		if md := strings.TrimSpace(s.Generic.Result.StepRenderInfo.Markdown); md != "" {
			for _, line := range strings.Split(md, "\n") {
				m := stepPlanLineRe.FindStringSubmatch(line)
				if len(m) != 3 {
					continue
				}
				title := compactLine(m[2], 70)
				if title == "" {
					continue
				}
				switch m[1] {
				case "-":
					continue
				case "x", "X":
					done++
					total++
				case ">":
					total++
					if inProgress == "" {
						inProgress = title
					}
				default:
					total++
				}
			}
			if total > 0 {
				return done, total, inProgress
			}
		}
	}

	var raw []byte
	if s.Generic != nil && len(s.Generic.Args) > 0 {
		raw = s.Generic.Args["steps"]
	}
	if len(raw) == 0 {
		if argsJSON := extractStepArgsJSON(s); argsJSON != "" {
			raw = []byte(argsJSON)
		}
	}
	if len(raw) == 0 {
		return 0, 0, ""
	}
	return parseStepPlanJSONSimple(raw)
}

func parseStepPlanJSONSimple(raw []byte) (done, total int, inProgress string) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return 0, 0, ""
	}
	if trimmed[0] == '"' {
		var inner string
		if err := json.Unmarshal(trimmed, &inner); err == nil {
			return parseStepPlanJSONSimple([]byte(inner))
		}
		return 0, 0, ""
	}
	if trimmed[0] == '{' {
		var wrap struct {
			Steps json.RawMessage `json:"steps"`
		}
		if err := json.Unmarshal(trimmed, &wrap); err == nil && len(wrap.Steps) > 0 {
			return parseStepPlanJSONSimple(wrap.Steps)
		}
		return 0, 0, ""
	}
	if trimmed[0] == '[' {
		var arr []struct {
			Title  string `json:"title"`
			Status string `json:"status"`
		}
		if err := json.Unmarshal(trimmed, &arr); err != nil {
			return 0, 0, ""
		}
		for _, it := range arr {
			title := compactLine(it.Title, 70)
			if title == "" || it.Status == "skipped" {
				continue
			}
			total++
			if it.Status == "done" {
				done++
			} else if it.Status == "in_progress" && inProgress == "" {
				inProgress = title
			}
		}
	}
	return done, total, inProgress
}

func describeUpstreamToolStep(s upstreamStep) string {
	if sum := extractStepToolSummary(s); sum != "" {
		return compactLine(sum, 88)
	}
	if s.Generic != nil && s.Generic.Result != nil && s.Generic.Result.StepRenderInfo != nil {
		if t := compactLine(s.Generic.Result.StepRenderInfo.Title, 88); t != "" {
			return t
		}
	}
	if s.InvokeSubagent != nil && len(s.InvokeSubagent.Subagents) > 0 {
		role := compactLine(firstNonEmpty(s.InvokeSubagent.Subagents[0].Role, s.InvokeSubagent.Subagents[0].TypeName), 50)
		if role != "" {
			return "子任务协同执行: " + role
		}
		return "子任务协同执行中…"
	}
	if s.RunCommand != nil {
		cmd := compactLine(firstNonEmpty(s.RunCommand.CommandLine, s.RunCommand.ProposedCommandLine), 76)
		if cmd != "" {
			return "执行命令: " + cmd
		}
	}
	if s.ViewFile != nil {
		if name := baseNameFromURI(s.ViewFile.AbsolutePathURI); name != "" {
			return "正在阅读 " + name
		}
	}
	if s.CodeAction != nil {
		uri := ""
		if s.CodeAction.ActionResult != nil {
			if s.CodeAction.ActionResult.Edit != nil {
				uri = s.CodeAction.ActionResult.Edit.AbsoluteURI
			}
			if uri == "" {
				uri = s.CodeAction.ActionResult.AbsoluteURI
			}
		}
		if uri == "" && s.CodeAction.ActionSpec != nil {
			if s.CodeAction.ActionSpec.EditFile != nil && s.CodeAction.ActionSpec.EditFile.Path != nil {
				uri = s.CodeAction.ActionSpec.EditFile.Path.AbsoluteURI
			} else if s.CodeAction.ActionSpec.CreateFile != nil && s.CodeAction.ActionSpec.CreateFile.Path != nil {
				uri = s.CodeAction.ActionSpec.CreateFile.Path.AbsoluteURI
			}
		}
		if name := baseNameFromURI(uri); name != "" {
			return "正在修改 " + name
		}
	}
	if s.GrepSearch != nil && strings.TrimSpace(s.GrepSearch.Query) != "" {
		return "正在检索: " + compactLine(s.GrepSearch.Query, 68)
	}
	if s.CodeSearch != nil && strings.TrimSpace(s.CodeSearch.Query) != "" {
		return "正在搜索代码: " + compactLine(s.CodeSearch.Query, 64)
	}
	if s.Find != nil && strings.TrimSpace(s.Find.Pattern) != "" {
		return "正在查找文件: " + compactLine(s.Find.Pattern, 64)
	}
	if s.ListDirectory != nil {
		if name := baseNameFromURI(s.ListDirectory.DirectoryPathURI); name != "" {
			return "正在浏览目录 " + name
		}
	}
	if s.SearchWeb != nil && strings.TrimSpace(s.SearchWeb.Query) != "" {
		return "正在搜索网页: " + compactLine(s.SearchWeb.Query, 64)
	}
	if s.ReadURLContent != nil && strings.TrimSpace(s.ReadURLContent.URL) != "" {
		return "正在读取网页: " + compactLine(s.ReadURLContent.URL, 64)
	}
	if s.McpTool != nil && strings.TrimSpace(s.McpTool.ToolName) != "" {
		return "正在调用工具: " + compactLine(s.McpTool.ToolName, 64)
	}
	if s.Metadata.ToolAction != "" {
		return compactLine(s.Metadata.ToolAction, 88)
	}
	return ""
}

func baseNameFromURI(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if u, err := url.Parse(raw); err == nil && u.Path != "" {
		raw = u.Path
	}
	raw = strings.ReplaceAll(raw, "\\", "/")
	name := path.Base(raw)
	if name == "." || name == "/" || name == "" {
		return ""
	}
	return name
}

func stripMarkdownInline(raw string) string {
	s := markdownLinkRe.ReplaceAllString(raw, "$1")
	s = strings.NewReplacer("**", "", "__", "", "~~", "").Replace(s)
	s = markdownEmphRe.ReplaceAllStringFunc(s, func(m string) string {
		return strings.ReplaceAll(m, "*", "")
	})
	return strings.Trim(strings.TrimSpace(s), "*")
}

func firstCleanLine(raw string, maxRunes int) string {
	cleaned := xmlTagBlockRe.ReplaceAllString(raw, "")
	for _, line := range strings.Split(cleaned, "\n") {
		t := strings.TrimSpace(markdownHeadingRe.ReplaceAllString(strings.TrimSpace(line), ""))
		if t == "" || strings.HasPrefix(t, "```") || strings.HasPrefix(t, "<") {
			continue
		}
		t = stripMarkdownInline(t)
		if t == "" {
			continue
		}
		return compactLine(t, maxRunes)
	}
	return ""
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
