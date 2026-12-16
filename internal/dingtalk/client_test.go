package dingtalk

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestSignURLAndRedact(t *testing.T) {
	fixedTime := time.UnixMilli(1700000000123)
	raw := "https://oapi.dingtalk.com/robot/send?access_token=topsecret123"
	secret := "SEC_test_secret_key"

	signed, err := SignURL(raw, secret, fixedTime)
	if err != nil {
		t.Fatalf("SignURL failed: %v", err)
	}
	u, err := url.Parse(signed)
	if err != nil {
		t.Fatalf("parse signed url failed: %v", err)
	}
	if got := u.Query().Get("timestamp"); got != "1700000000123" {
		t.Fatalf("unexpected timestamp: %q", got)
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("1700000000123\n" + secret))
	wantSign := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	if got := u.Query().Get("sign"); got != wantSign {
		t.Fatalf("unexpected sign: got %q want %q", got, wantSign)
	}

	redacted := RedactWebhookURL(signed)
	if strings.Contains(redacted, "topsecret123") || strings.Contains(redacted, wantSign) {
		t.Fatalf("redacted url leaked secret: %s", redacted)
	}
}

func TestBuildPayloadStyles(t *testing.T) {
	// 默认有链接且无 @ 时应生成 actionCard
	card := BuildPayload(SendOptions{
		Style:         "action_card",
		KeywordPrefix: "NexusWork",
	}, Message{
		Title:     "发布单上线成功",
		Markdown:  "REL-10 已完成生产发布",
		ActionURL: "https://nexuswork.example.com/w/rd/entities/REL-10",
	})
	if card["msgtype"] != "actionCard" {
		t.Fatalf("expected actionCard, got %v", card["msgtype"])
	}
	ac := card["actionCard"].(map[string]any)
	if !strings.Contains(ac["title"].(string), "[NexusWork]") {
		t.Fatalf("expected keyword prefix in title, got %v", ac["title"])
	}

	// 有 @ 手机号时自动切换为 markdown 并在正文拼接 @手机号
	md := BuildPayload(SendOptions{
		Style:     "action_card",
		AtMobiles: []string{"13800138000"},
	}, Message{
		Title:     "待决策提醒",
		Markdown:  "请审批发布方案",
		ActionURL: "https://nexuswork.example.com/w/rd/decisions",
	})
	if md["msgtype"] != "markdown" {
		t.Fatalf("expected markdown when atMobiles set, got %v", md["msgtype"])
	}
	mdObj := md["markdown"].(map[string]any)
	if !strings.Contains(mdObj["text"].(string), "@13800138000") {
		t.Fatalf("expected @mobile in markdown text, got %v", mdObj["text"])
	}
}

func TestClientSendSuccessAndError(t *testing.T) {
	var receivedBody map[string]any
	var receivedSign string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedSign = r.URL.Query().Get("sign")
		_ = json.NewDecoder(r.Body).Decode(&receivedBody)
		if r.URL.Query().Get("fail") == "1" {
			_, _ = w.Write([]byte(`{"errcode":310000,"errmsg":"sign not match"}`))
			return
		}
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok"}`))
	}))
	defer srv.Close()

	c := NewClient(5 * time.Second)
	err := c.Send(context.Background(), SendOptions{
		WebhookURL: srv.URL + "?access_token=abc",
		Secret:     "SEC123456",
		Style:      "markdown",
	}, Message{
		Title:    "测试标题",
		Markdown: "测试正文",
	})
	if err != nil {
		t.Fatalf("expected send success, got %v", err)
	}
	if receivedSign == "" {
		t.Fatalf("expected non-empty sign query param")
	}
	if receivedBody["msgtype"] != "markdown" {
		t.Fatalf("unexpected msgtype: %v", receivedBody["msgtype"])
	}

	err = c.Send(context.Background(), SendOptions{
		WebhookURL: srv.URL + "?access_token=abc&fail=1",
	}, Message{Title: "fail"})
	if err == nil || !strings.Contains(err.Error(), "安全校验未通过") {
		t.Fatalf("expected humanized 310000 error, got %v", err)
	}
}
