package dingtalk

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	defaultTimeout      = 8 * time.Second
	maxResponseBodySize = 64 * 1024
)

// Client 钉钉自定义群机器人 HTTP 客户端
type Client struct {
	httpClient *http.Client
	nowFunc    func() time.Time
}

// NewClient 创建带显式超时的钉钉客户端
func NewClient(timeout time.Duration) *Client {
	if timeout <= 0 || timeout > 10*time.Second {
		timeout = defaultTimeout
	}
	return &Client{
		httpClient: &http.Client{Timeout: timeout},
		nowFunc:    time.Now,
	}
}

// SendOptions 单次推送配置参数
type SendOptions struct {
	WebhookURL    string
	Secret        string   // 钉钉机器人加签密钥（可选，SEC 开头）
	KeywordPrefix string   // 钉钉自定义关键词前缀（可选）
	Style         string   // action_card | markdown
	AtMobiles     []string // 需要 @ 提醒的手机号列表
	IsAtAll       bool     // 是否 @ 所有人
}

// Message 待发送的规范化消息内容
type Message struct {
	Title       string
	Markdown    string
	ActionTitle string // action_card 按钮文案，默认「前往查看」
	ActionURL   string // 跳转链接（可选）
}

type dingTalkAPIResponse struct {
	ErrCode int    `json:"errcode"`
	ErrMsg  string `json:"errmsg"`
}

// ValidateWebhookURL 校验钉钉 Webhook 地址合法性
func ValidateWebhookURL(raw string) (*url.URL, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, fmt.Errorf("请先填写钉钉群机器人 Webhook 地址")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, fmt.Errorf("钉钉 Webhook 地址格式无效，必须以 http:// 或 https:// 开头")
	}
	return parsed, nil
}

// RedactWebhookURL 对 Webhook 地址中的敏感查询参数（如 access_token、sign）进行脱敏
func RedactWebhookURL(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "[INVALID_URL]"
	}
	q := parsed.Query()
	for _, key := range []string{"access_token", "sign", "secret", "token"} {
		if q.Has(key) {
			q.Set(key, "[REDACTED]")
		}
	}
	parsed.RawQuery = q.Encode()
	return parsed.String()
}

// SignURL 按钉钉自定义机器人安全规范为 Webhook 附加 timestamp 与 HMAC-SHA256 sign 参数
func SignURL(rawURL, secret string, now time.Time) (string, error) {
	parsed, err := ValidateWebhookURL(rawURL)
	if err != nil {
		return "", err
	}
	sec := strings.TrimSpace(secret)
	if sec == "" {
		return parsed.String(), nil
	}
	tsMs := strconv.FormatInt(now.UnixMilli(), 10)
	stringToSign := tsMs + "\n" + sec
	mac := hmac.New(sha256.New, []byte(sec))
	mac.Write([]byte(stringToSign))
	sign := base64.StdEncoding.EncodeToString(mac.Sum(nil))

	q := parsed.Query()
	q.Set("timestamp", tsMs)
	q.Set("sign", sign)
	parsed.RawQuery = q.Encode()
	return parsed.String(), nil
}

// BuildPayload 构造钉钉机器人请求体。
// 说明：钉钉官方 actionCard 类型不支持 @ 成员；当显式配置了 @ 手机号或 @ 所有人时，自动采用 markdown 模式以确保提醒真实生效。
func BuildPayload(opts SendOptions, msg Message) map[string]any {
	title := strings.TrimSpace(msg.Title)
	if title == "" {
		title = "NexusWork 协同通知"
	}
	if kw := strings.TrimSpace(opts.KeywordPrefix); kw != "" && !strings.Contains(title, kw) {
		title = fmt.Sprintf("[%s] %s", kw, title)
	}

	body := strings.TrimSpace(msg.Markdown)
	if body == "" {
		body = title
	}
	if kw := strings.TrimSpace(opts.KeywordPrefix); kw != "" && !strings.Contains(body, kw) {
		body = fmt.Sprintf("**[%s]**\n\n%s", kw, body)
	}

	style := strings.ToLower(strings.TrimSpace(opts.Style))
	hasAt := opts.IsAtAll || len(opts.AtMobiles) > 0
	actionURL := strings.TrimSpace(msg.ActionURL)

	// 无 @ 需求且配置为 action_card（默认）且带跳转链接时，使用交互卡片
	if (style == "" || style == "action_card") && !hasAt && actionURL != "" {
		btnTitle := strings.TrimSpace(msg.ActionTitle)
		if btnTitle == "" {
			btnTitle = "前往 NexusWork 查看"
		}
		return map[string]any{
			"msgtype": "actionCard",
			"actionCard": map[string]any{
				"title":          title,
				"text":           fmt.Sprintf("### %s\n\n%s", title, body),
				"singleTitle":    btnTitle,
				"singleURL":      actionURL,
				"btnOrientation": "0",
			},
		}
	}

	// Markdown 模式（支持链接与 @ 成员）
	mdText := fmt.Sprintf("### %s\n\n%s", title, body)
	if actionURL != "" {
		btnTitle := strings.TrimSpace(msg.ActionTitle)
		if btnTitle == "" {
			btnTitle = "前往 NexusWork 查看"
		}
		mdText += fmt.Sprintf("\n\n[%s](%s)", btnTitle, actionURL)
	}
	if len(opts.AtMobiles) > 0 {
		mentions := make([]string, 0, len(opts.AtMobiles))
		for _, m := range opts.AtMobiles {
			mentions = append(mentions, "@"+m)
		}
		mdText += "\n\n" + strings.Join(mentions, " ")
	}

	payload := map[string]any{
		"msgtype": "markdown",
		"markdown": map[string]any{
			"title": title,
			"text":  mdText,
		},
	}
	if hasAt {
		payload["at"] = map[string]any{
			"atMobiles": opts.AtMobiles,
			"isAtAll":   opts.IsAtAll,
		}
	}
	return payload
}

// Send 向钉钉群机器人推送消息并校验钉钉业务响应码
func (c *Client) Send(ctx context.Context, opts SendOptions, msg Message) error {
	signedURL, err := SignURL(opts.WebhookURL, opts.Secret, c.nowFunc())
	if err != nil {
		return err
	}
	payload := BuildPayload(opts, msg)
	rawBody, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("序列化钉钉消息失败：%w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, signedURL, bytes.NewReader(rawBody))
	if err != nil {
		return fmt.Errorf("构建钉钉请求失败：%w", err)
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("调用钉钉 Webhook（%s）超时或网络不可达：%w", RedactWebhookURL(opts.WebhookURL), err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBodySize))
	if err != nil {
		return fmt.Errorf("读取钉钉响应失败：%w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("钉钉 Webhook 返回异常 HTTP %d：%s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}

	var apiResp dingTalkAPIResponse
	if err := json.Unmarshal(respBytes, &apiResp); err != nil {
		return fmt.Errorf("解析钉钉响应 JSON 失败：%w", err)
	}
	if apiResp.ErrCode != 0 {
		return fmt.Errorf("钉钉机器人拒绝消息（errcode=%d）：%s", apiResp.ErrCode, humanizeDingTalkError(apiResp.ErrCode, apiResp.ErrMsg))
	}
	return nil
}

func humanizeDingTalkError(code int, rawMsg string) string {
	switch code {
	case 310000:
		return fmt.Sprintf("安全校验未通过（请检查加签密钥、自定义关键词或 IP 白名单，原始信息：%s）", rawMsg)
	case 300001:
		return fmt.Sprintf("Webhook access_token 无效或已失效（原始信息：%s）", rawMsg)
	case 130101:
		return fmt.Sprintf("触发钉钉群机器人限流（每分钟上限 20 条，原始信息：%s）", rawMsg)
	default:
		return rawMsg
	}
}
