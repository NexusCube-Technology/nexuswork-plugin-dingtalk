package protocol

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func signRequest(req *http.Request, secret string, body []byte) {
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "."))
	mac.Write(body)
	req.Header.Set("X-NexusWork-Timestamp", ts)
	req.Header.Set("X-NexusWork-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
}

func TestManifestAndLiveness(t *testing.T) {
	srv := NewServer(ServerOptions{PublicBaseURL: "https://dingtalk-plugin.example.com"})

	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /healthz, got %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/manifest.json", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /manifest.json, got %d", rec.Code)
	}
	var mf Manifest
	if err := json.Unmarshal(rec.Body.Bytes(), &mf); err != nil {
		t.Fatalf("unmarshal manifest failed: %v", err)
	}
	if mf.Key != PluginKey || mf.Runtime == nil || mf.Runtime.Type != "container" {
		t.Fatalf("unexpected manifest: %+v", mf)
	}
}

func TestHMACVerification(t *testing.T) {
	srv := NewServer(ServerOptions{SigningSecret: "my-secret"})
	body := []byte(`{"pluginKey":"dingtalk_notification","workspace":"rd","config":{}}`)

	req := httptest.NewRequest(http.MethodPost, "/health", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without signature, got %d", rec.Code)
	}

	req2 := httptest.NewRequest(http.MethodPost, "/health", bytes.NewReader(body))
	signRequest(req2, "my-secret", body)
	rec2 := httptest.NewRecorder()
	srv.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid signature, got %d: %s", rec2.Code, rec2.Body.String())
	}
}

func TestNotifyFiltersActionAndMCP(t *testing.T) {
	var sentCount atomic.Int32
	var lastPayload map[string]any
	mockDingTalk := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sentCount.Add(1)
		_ = json.NewDecoder(r.Body).Decode(&lastPayload)
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok"}`))
	}))
	defer mockDingTalk.Close()

	srv := NewServer(ServerOptions{})

	// 1. /health 应触发一次测试卡片发送
	healthBody, _ := json.Marshal(HealthRequest{
		PluginKey: PluginKey,
		Workspace: "rd_default",
		Instance:  "研发群",
		Config:    map[string]string{"webhookUrl": mockDingTalk.URL + "?access_token=t1"},
	})
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/health", bytes.NewReader(healthBody)))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("unexpected health response: %d %s", rec.Code, rec.Body.String())
	}
	if sentCount.Load() != 1 {
		t.Fatalf("expected 1 webhook call after /health, got %d", sentCount.Load())
	}

	// 2. /notify 未命中 subscribedEvents 时应跳过
	notifySkipBody, _ := json.Marshal(NotifyRequest{
		PluginKey: PluginKey,
		Workspace: "rd_default",
		Message: NotifyMessage{
			EventType: "entity.commented",
			Title:     "普通评论",
			Body:      "hello",
		},
		Config: map[string]string{
			"webhookUrl":       mockDingTalk.URL + "?access_token=t1",
			"subscribedEvents": "decision.raised,bug.reported",
		},
	})
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/notify", bytes.NewReader(notifySkipBody)))
	if !strings.Contains(rec.Body.String(), "skipped_by_filter") || sentCount.Load() != 1 {
		t.Fatalf("expected skipped_by_filter, got %s (calls=%d)", rec.Body.String(), sentCount.Load())
	}

	// 3. /notify 智能体测试提报的缺陷默认应跳过
	agentBugBody, _ := json.Marshal(NotifyRequest{
		PluginKey: PluginKey,
		Workspace: "rd_default",
		Message: NotifyMessage{
			EventType: "bug.reported",
			Title:     "自动化测试缺陷",
			Body:      "detail",
			Meta:      map[string]any{"source": "agent_test", "entityTypeKey": "bug"},
		},
		Config: map[string]string{
			"webhookUrl":              mockDingTalk.URL + "?access_token=t1",
			"subscribedEvents":        "bug.reported",
			"notifyAgentReportedBugs": "false",
		},
	})
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/notify", bytes.NewReader(agentBugBody)))
	if !strings.Contains(rec.Body.String(), "skipped_by_filter") || sentCount.Load() != 1 {
		t.Fatalf("expected agent bug skipped, got %s (calls=%d)", rec.Body.String(), sentCount.Load())
	}

	// 4. /notify 命中决策超时并配置了 atAllEvents 时应发送并 @所有人
	notifySendBody, _ := json.Marshal(NotifyRequest{
		PluginKey: PluginKey,
		Workspace: "rd_default",
		Message: NotifyMessage{
			EventType:  "decision.overdue",
			EntityCode: "REL-88",
			Title:      "生产发布审批超时",
			Body:       "请负责人尽快拍板",
			URL:        "https://nexuswork.example.com/w/rd/entities/REL-88",
		},
		Config: map[string]string{
			"webhookUrl":       mockDingTalk.URL + "?access_token=t1",
			"subscribedEvents": "decision.overdue",
			"atAllEvents":      "decision.overdue",
		},
	})
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/notify", bytes.NewReader(notifySendBody)))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"sent"`) || sentCount.Load() != 2 {
		t.Fatalf("expected sent on decision.overdue, got %d %s (calls=%d)", rec.Code, rec.Body.String(), sentCount.Load())
	}
	atObj, _ := lastPayload["at"].(map[string]any)
	if atObj["isAtAll"] != true {
		t.Fatalf("expected isAtAll=true, got %+v", lastPayload)
	}

	// 5. /action 手动推送实体进展
	actionBody, _ := json.Marshal(ActionRequest{
		PluginKey: PluginKey,
		Workspace: "rd_default",
		ActionKey: "push_entity_update",
		Entity: EntityContext{
			EntityCode:    "REQ-12",
			Title:         "接入钉钉群通知",
			CurrentNodeID: "testing",
			WebURL:        "https://nexuswork.example.com/w/rd/entities/REQ-12",
		},
		Params: map[string]string{"remark": "联调全部通过"},
		Config: map[string]string{"webhookUrl": mockDingTalk.URL + "?access_token=t1"},
	})
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/action", bytes.NewReader(actionBody)))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ok":true`) || sentCount.Load() != 3 {
		t.Fatalf("expected action ok, got %d %s (calls=%d)", rec.Code, rec.Body.String(), sentCount.Load())
	}

	// 6. /mcp-tool 默认关闭 allowAgentNotify 时拒绝，开启后放行
	mcpBodyDenied, _ := json.Marshal(MCPToolRequest{
		PluginKey: PluginKey,
		Workspace: "rd_default",
		ToolName:  "send_group_notice",
		Entity:    EntityContext{EntityCode: "REQ-12"},
		Arguments: map[string]any{"title": "AI 进展", "content": "已完成代码自测"},
		Config:    map[string]string{"webhookUrl": mockDingTalk.URL + "?access_token=t1", "allowAgentNotify": "false"},
	})
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/mcp-tool", bytes.NewReader(mcpBodyDenied)))
	if !strings.Contains(rec.Body.String(), `"isError":true`) || sentCount.Load() != 3 {
		t.Fatalf("expected mcp denied when allowAgentNotify=false, got %s", rec.Body.String())
	}

	mcpBodyAllowed, _ := json.Marshal(MCPToolRequest{
		PluginKey: PluginKey,
		Workspace: "rd_default",
		ToolName:  "send_group_notice",
		Entity:    EntityContext{EntityCode: "REQ-12"},
		Arguments: map[string]any{"title": "AI 进展", "content": "已完成代码自测", "at_mobiles": "13800138000"},
		Config:    map[string]string{"webhookUrl": mockDingTalk.URL + "?access_token=t1", "allowAgentNotify": "true"},
	})
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/mcp-tool", bytes.NewReader(mcpBodyAllowed)))
	if !strings.Contains(rec.Body.String(), `"ok":true`) || sentCount.Load() != 4 {
		t.Fatalf("expected mcp allowed when allowAgentNotify=true, got %s (calls=%d)", rec.Body.String(), sentCount.Load())
	}
}
