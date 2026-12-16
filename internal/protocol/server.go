package protocol

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/NexusCube-Technology/nexuswork-plugin-dingtalk/internal/dingtalk"
)

const maxInboundBodyBytes = 2 * 1024 * 1024

// ServerOptions 远程 HTTP 插件服务启动参数
type ServerOptions struct {
	PublicBaseURL string
	SigningSecret string
	ClientTimeout time.Duration
}

// Server 实现 NexusWork HTTP Plugin Protocol v1 钉钉通知与协同切面
type Server struct {
	opts   ServerOptions
	client *dingtalk.Client
	mux    *http.ServeMux
}

// NewServer 创建并挂载全部协议路由
func NewServer(opts ServerOptions) *Server {
	s := &Server{
		opts:   opts,
		client: dingtalk.NewClient(opts.ClientTimeout),
		mux:    http.NewServeMux(),
	}
	s.mux.HandleFunc("GET /manifest.json", s.handleManifest)
	s.mux.HandleFunc("GET /health", s.handleLiveness)
	s.mux.HandleFunc("GET /healthz", s.handleLiveness)
	s.mux.HandleFunc("POST /health", s.wrapSigned(s.handleHealth))
	s.mux.HandleFunc("POST /notify", s.wrapSigned(s.handleNotify))
	s.mux.HandleFunc("POST /action", s.wrapSigned(s.handleAction))
	s.mux.HandleFunc("POST /mcp-tool", s.wrapSigned(s.handleMCPTool))
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) handleLiveness(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"plugin":  PluginKey,
		"version": PluginVersion,
	})
}

func (s *Server) handleManifest(w http.ResponseWriter, r *http.Request) {
	ep := strings.TrimRight(strings.TrimSpace(s.opts.PublicBaseURL), "/")
	if ep == "" {
		scheme := "http"
		if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
			scheme = "https"
		}
		if r.Host != "" {
			ep = scheme + "://" + r.Host
		}
	}
	writeJSON(w, http.StatusOK, BuildManifest(ep))
}

func (s *Server) wrapSigned(next func(http.ResponseWriter, *http.Request, []byte)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(io.LimitReader(r.Body, maxInboundBodyBytes))
		if err != nil {
			writeError(w, http.StatusBadRequest, "读取请求体失败")
			return
		}
		if sec := strings.TrimSpace(s.opts.SigningSecret); sec != "" {
			if err := verifyHMACSignature(sec, r.Header.Get("X-NexusWork-Timestamp"), body, r.Header.Get("X-NexusWork-Signature")); err != nil {
				writeError(w, http.StatusUnauthorized, err.Error())
				return
			}
		}
		next(w, r, body)
	}
}

func verifyHMACSignature(secret, tsHeader string, rawBody []byte, sigHeader string) error {
	ts, err := strconv.ParseInt(strings.TrimSpace(tsHeader), 10, 64)
	if err != nil {
		return fmt.Errorf("缺少或非法的 X-NexusWork-Timestamp 请求头")
	}
	if math.Abs(float64(time.Now().Unix()-ts)) > 300 {
		return fmt.Errorf("请求时间戳已过期（超过 300 秒）")
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(tsHeader + "."))
	mac.Write(rawBody)
	expected := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(expected), []byte(strings.TrimSpace(sigHeader))) {
		return fmt.Errorf("X-NexusWork-Signature 签名校验失败")
	}
	return nil
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request, body []byte) {
	var req HealthRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeError(w, http.StatusBadRequest, "解析 /health 请求失败")
		return
	}
	if _, err := dingtalk.ValidateWebhookURL(req.Config["webhookUrl"]); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "message": err.Error()})
		return
	}

	instanceLabel := firstNonEmpty(req.Instance, "默认实例")
	wsLabel := firstNonEmpty(req.Workspace, "unknown")
	opts := buildSendOptions(req.Config, nil, false)
	msg := dingtalk.Message{
		Title: "NexusWork 钉钉群机器人连通性测试",
		Markdown: fmt.Sprintf(
			"工作空间 `%s` 的钉钉群机器人 **「%s」** 连接校验通过。\n\n- 订阅事件：`%s`\n- 消息样式：`%s`",
			wsLabel,
			instanceLabel,
			firstNonEmpty(req.Config["subscribedEvents"], "*"),
			firstNonEmpty(req.Config["messageStyle"], "action_card"),
		),
	}
	if err := s.client.Send(r.Context(), opts, msg); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      false,
			"message": fmt.Sprintf("钉钉 Webhook 测试发送失败：%v", err),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"message": "钉钉群机器人连通正常，测试消息已送达目标群聊",
	})
}

func (s *Server) handleNotify(w http.ResponseWriter, r *http.Request, body []byte) {
	var req NotifyRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeError(w, http.StatusBadRequest, "解析 /notify 请求失败")
		return
	}
	if _, err := dingtalk.ValidateWebhookURL(req.Config["webhookUrl"]); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	msg := req.Message
	if msg.EventType != "plugin.test" {
		if !matchesCSVFilter(req.Config["subscribedEvents"], msg.EventType, true) {
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "skipped_by_filter"})
			return
		}
		if shouldSkipAgentReportedBug(req.Config, msg) {
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "skipped_by_filter"})
			return
		}
		if msg.Meta != nil {
			if etKey, _ := msg.Meta["entityTypeKey"].(string); strings.TrimSpace(etKey) != "" {
				if !matchesCSVFilter(req.Config["entityTypeFilters"], etKey, true) {
					writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "skipped_by_filter"})
					return
				}
			}
		}
	}

	isAtAll := matchesCSVFilter(req.Config["atAllEvents"], msg.EventType, false)
	opts := buildSendOptions(req.Config, nil, isAtAll)
	dtMsg := formatNotifyMessage(req.Workspace, msg)

	if err := s.client.Send(r.Context(), opts, dtMsg); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"message": "sent",
	})
}

func (s *Server) handleAction(w http.ResponseWriter, r *http.Request, body []byte) {
	var req ActionRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeError(w, http.StatusBadRequest, "解析 /action 请求失败")
		return
	}
	if req.ActionKey != "push_entity_update" {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("未知的插件动作：%s", req.ActionKey))
		return
	}
	if _, err := dingtalk.ValidateWebhookURL(req.Config["webhookUrl"]); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "message": err.Error()})
		return
	}

	code := firstNonEmpty(req.Entity.EntityCode, req.Entity.EntityID, "未命名事项")
	title := firstNonEmpty(req.Entity.Title, code)
	remark := strings.TrimSpace(req.Params["remark"])
	atAll := isTruthy(req.Params["atAll"])

	var lines []string
	lines = append(lines, fmt.Sprintf("- **事项编号**：`%s`", code))
	lines = append(lines, fmt.Sprintf("- **事项标题**：%s", title))
	if req.Entity.CurrentNodeID != "" {
		lines = append(lines, fmt.Sprintf("- **当前节点**：`%s`", req.Entity.CurrentNodeID))
	}
	if req.Entity.Status != "" {
		lines = append(lines, fmt.Sprintf("- **当前状态**：`%s`", req.Entity.Status))
	}
	if remark != "" {
		lines = append(lines, fmt.Sprintf("\n> %s", remark))
	}

	opts := buildSendOptions(req.Config, nil, atAll)
	err := s.client.Send(r.Context(), opts, dingtalk.Message{
		Title:       fmt.Sprintf("事项进展播报：%s", code),
		Markdown:    strings.Join(lines, "\n"),
		ActionTitle: "查看事项详情",
		ActionURL:   req.Entity.WebURL,
	})
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      false,
			"message": fmt.Sprintf("推送钉钉群失败：%v", err),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"message": fmt.Sprintf("已将 %s 当前进展推送至钉钉群", code),
	})
}

func (s *Server) handleMCPTool(w http.ResponseWriter, r *http.Request, body []byte) {
	var req MCPToolRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeError(w, http.StatusBadRequest, "解析 /mcp-tool 请求失败")
		return
	}
	if req.ToolName != "send_group_notice" {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      false,
			"isError": true,
			"error":   fmt.Sprintf("不支持的 MCP 工具：%s", req.ToolName),
		})
		return
	}
	if !isTruthy(req.Config["allowAgentNotify"]) {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      false,
			"isError": true,
			"error":   "当前钉钉插件实例未开启「允许智能体通过 MCP 向钉钉群发送播报」，已拒绝执行",
		})
		return
	}

	title := strings.TrimSpace(asString(req.Arguments["title"]))
	content := strings.TrimSpace(asString(req.Arguments["content"]))
	if title == "" || content == "" {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      false,
			"isError": true,
			"error":   "参数 title 与 content 均为必填项",
		})
		return
	}

	extraMobiles := splitCSV(asString(req.Arguments["at_mobiles"]))
	opts := buildSendOptions(req.Config, extraMobiles, false)

	code := firstNonEmpty(req.Entity.EntityCode, req.Entity.EntityID)
	header := "[AI 协同播报] " + title
	var md strings.Builder
	if code != "" {
		fmt.Fprintf(&md, "> 关联事项：`%s`（工作空间：`%s`）\n\n", code, firstNonEmpty(req.Workspace, "-"))
	}
	md.WriteString(content)

	if err := s.client.Send(r.Context(), opts, dingtalk.Message{
		Title:       header,
		Markdown:    md.String(),
		ActionTitle: "前往查看事项",
		ActionURL:   req.Entity.WebURL,
	}); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      false,
			"isError": true,
			"error":   fmt.Sprintf("发送钉钉群播报失败：%v", err),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":   true,
		"text": fmt.Sprintf("已成功向钉钉群发送播报：「%s」", title),
		"data": map[string]any{
			"entityCode": code,
			"title":      title,
		},
	})
}

// ---------- 辅助函数与过滤规则 ----------

func buildSendOptions(cfg map[string]string, overrideMobiles []string, isAtAll bool) dingtalk.SendOptions {
	mobiles := splitCSV(cfg["atMobiles"])
	if len(overrideMobiles) > 0 {
		seen := make(map[string]struct{}, len(mobiles))
		for _, m := range mobiles {
			seen[m] = struct{}{}
		}
		for _, m := range overrideMobiles {
			if _, ok := seen[m]; !ok {
				mobiles = append(mobiles, m)
				seen[m] = struct{}{}
			}
		}
	}
	return dingtalk.SendOptions{
		WebhookURL:    cfg["webhookUrl"],
		Secret:        cfg["dingtalkSecret"],
		KeywordPrefix: cfg["keywordPrefix"],
		Style:         cfg["messageStyle"],
		AtMobiles:     mobiles,
		IsAtAll:       isAtAll,
	}
}

func formatNotifyMessage(workspace string, msg NotifyMessage) dingtalk.Message {
	badge := eventBadge(msg.EventType)
	title := firstNonEmpty(msg.Title, "NexusWork 事件通知")
	if badge != "" && !strings.HasPrefix(title, badge) {
		title = badge + " " + title
	}

	var metaLines []string
	wsDisplay := firstNonEmpty(msg.WorkspaceName, msg.WorkspaceSlug, workspace)
	if wsDisplay != "" {
		metaLines = append(metaLines, fmt.Sprintf("- **工作空间**：%s", wsDisplay))
	}
	if msg.EntityCode != "" {
		metaLines = append(metaLines, fmt.Sprintf("- **事项编号**：`%s`", msg.EntityCode))
	}
	if msg.EventType != "" {
		metaLines = append(metaLines, fmt.Sprintf("- **触发事件**：`%s`", msg.EventType))
	}

	var md strings.Builder
	if len(metaLines) > 0 {
		md.WriteString(strings.Join(metaLines, "\n"))
		md.WriteString("\n\n---\n\n")
	}
	md.WriteString(strings.TrimSpace(msg.Body))

	return dingtalk.Message{
		Title:       title,
		Markdown:    md.String(),
		ActionTitle: "前往 NexusWork 处理",
		ActionURL:   firstNonEmpty(msg.URL, msg.WebURL),
	}
}

func eventBadge(eventType string) string {
	switch strings.ToLower(strings.TrimSpace(eventType)) {
	case "decision.raised":
		return "[待决策]"
	case "decision.overdue":
		return "[决策超时]"
	case "bug.reported":
		return "[缺陷告警]"
	case "entity.released":
		return "[上线喜报]"
	default:
		return ""
	}
}

func shouldSkipAgentReportedBug(cfg map[string]string, msg NotifyMessage) bool {
	if msg.EventType != "bug.reported" || msg.Meta == nil {
		return false
	}
	source, _ := msg.Meta["source"].(string)
	source = strings.TrimSpace(strings.ToLower(source))
	if source != "agent_test" && source != "agent" {
		return false
	}
	return !isTruthy(cfg["notifyAgentReportedBugs"])
}

func matchesCSVFilter(rawFilter, value string, emptyMeansAll bool) bool {
	trimmed := strings.TrimSpace(rawFilter)
	if trimmed == "" {
		return emptyMeansAll
	}
	if trimmed == "*" {
		return true
	}
	for _, part := range splitCSV(trimmed) {
		if strings.EqualFold(part, strings.TrimSpace(value)) {
			return true
		}
	}
	return false
}

func splitCSV(raw string) []string {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == ' ' || r == '，'
	})
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func isTruthy(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "true", "1", "yes", "on":
		return true
	default:
		return false
	}
}

func asString(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"ok": false, "error": msg})
}
