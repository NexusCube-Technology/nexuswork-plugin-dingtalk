package protocol

import "strings"

const (
	PluginKey     = "dingtalk_notification"
	PluginVersion = "1.0.0"
)

// BuildManifest 构造符合 NexusWork HTTP Plugin Protocol v1 的完整插件清单
func BuildManifest(endpointURL string) Manifest {
	ep := strings.TrimRight(strings.TrimSpace(endpointURL), "/")
	if ep == "" {
		ep = "http://nexuswork-plugin-dingtalk:8080"
	}
	return Manifest{
		Key:           PluginKey,
		DisplayName:   "钉钉群机器人通知",
		Category:      "notification",
		CategoryLabel: "消息通知",
		Description:   "将待决策提醒、线上缺陷告警、发版上线喜报与人机接力事件实时推送至钉钉群，支持加签安全校验、交互卡片与 Markdown 排版、定向 @ 提醒、手动播报与受控 AI MCP 工具。",
		Author:        "NexusWork Official",
		Version:       PluginVersion,
		HomepageURL:   "https://github.com/NexusCube-Technology/nexuswork-plugin-dingtalk",
		EndpointURL:   ep,
		Runtime: &RuntimeSpec{
			Type:        "container",
			Image:       "ghcr.io/nexuscube-technology/nexuswork-plugin-dingtalk:" + PluginVersion,
			Port:        8080,
			HealthPath:  "/healthz",
			CPULimit:    "200m",
			MemoryLimit: "128Mi",
		},
		Tags: []string{"钉钉", "DingTalk", "群通知", "告警", "MCP"},
		Traits: []string{
			"notification",
			"action",
			"mcp_tool",
		},
		SupportsMultiInstance: true,
		ReadmeMarkdown: strings.TrimSpace(`
## 钉钉群机器人通知插件

将 NexusWork 的待决策挂起、超时提醒、缺陷提报、发布完成等关键事件实时推送到钉钉群聊，并支持在事项详情一键手动播报或按实例授权 AI 智能体发送阶段进展。

### 快速接入步骤
1. **创建钉钉自定义机器人**：打开目标钉钉群 → 群设置 → **机器人** → 添加 **自定义（通过 Webhook 接入自定义服务）**，复制生成的 Webhook 地址。
2. **推荐开启「加签」安全设置**：勾选 **加签** 后，将 ` + "`SEC...`" + ` 密钥填入本插件的 **钉钉加签密钥**（落库 AES-256-GCM 加密存储）。若采用「自定义关键词」，请在高级配置中填写 **自定义关键词前缀**。
3. **测试连通并按需配置多群**：点击 **「测试」** 确认群内收到测试消息；同一工作空间支持添加多个钉钉机器人实例（如「研发告警群」「发版播报群」），分别按订阅事件与实体类型分流。

### 高级能力与安全边界
- **防刷屏保护**：默认关闭「推送智能体测试/执行中上报的缺陷」，避免 AI 自动化测试提报缺陷造成群聊刷屏。
- **定向 @ 提醒**：可在高级配置中指定手机号列表，或仅在指定高优事件（如 ` + "`decision.overdue,entity.released`" + `）触发 ` + "`@所有人`" + `。
- **AI 受控播报**：` + "`send_group_notice`" + ` MCP 工具默认关闭，须管理员手动开启「允许智能体通过 MCP 向钉钉群发送播报」，且仅在实体处于 Agent 节点时放行。
`),
		ConfigSchema: []ConfigFieldSpec{
			{
				Key:         "webhookUrl",
				Label:       "钉钉群机器人 Webhook 地址",
				Type:        "url",
				Required:    true,
				Placeholder: "https://oapi.dingtalk.com/robot/send?access_token=xxxxxxxx",
				HelpText:    "在钉钉群设置 → 机器人 → 自定义机器人中获取（日志中自动脱敏 access_token）",
			},
			{
				Key:         "dingtalkSecret",
				Label:       "钉钉加签密钥（推荐）",
				Type:        "password",
				Secret:      true,
				Placeholder: "SECxxxxxxxxxxxxxxxx",
				HelpText:    "在钉钉机器人安全设置勾选「加签」后生成，推送时自动计算 HMAC-SHA256 签名",
			},
			{
				Key:          "subscribedEvents",
				Label:        "订阅通知事件（逗号分隔，* 表示全量）",
				Type:         "text",
				DefaultValue: "decision.raised,decision.overdue,bug.reported,entity.released",
				Placeholder:  "decision.raised,decision.overdue,bug.reported,entity.released",
				HelpText:     "仅向当前钉钉群推送命中列表的业务事件",
			},
			{
				Key:          "notifyAgentReportedBugs",
				Label:        "推送智能体测试/执行中上报的缺陷",
				Type:         "boolean",
				DefaultValue: "false",
				HelpText:     "默认关闭：仅推送人工或外部通道上报的缺陷，避免 AI 测试提报缺陷刷屏",
			},
			{
				Key:          "messageStyle",
				Label:        "消息卡片样式",
				Type:         "select",
				Advanced:     true,
				DefaultValue: "action_card",
				HelpText:     "交互卡片带底部跳转按钮；配置了 @ 提醒时将自动切换为 Markdown 以确保钉钉客户端高亮提醒",
				Options: []ConfigFieldOption{
					{Value: "action_card", Label: "交互卡片（ActionCard，推荐）"},
					{Value: "markdown", Label: "富文本 Markdown"},
				},
			},
			{
				Key:         "keywordPrefix",
				Label:       "自定义关键词前缀（可选）",
				Type:        "text",
				Advanced:    true,
				Placeholder: "例如 NexusWork",
				HelpText:    "若钉钉机器人安全设置使用「自定义关键词」，填写后将自动附加到消息标题与正文",
			},
			{
				Key:         "entityTypeFilters",
				Label:       "限定实体类型（可选，逗号分隔，留空不限）",
				Type:        "text",
				Advanced:    true,
				Placeholder: "release,bug,requirement",
				HelpText:    "例如填 release 表示仅播报发布类事项的通知",
			},
			{
				Key:         "atMobiles",
				Label:       "默认 @ 提醒手机号（可选，逗号分隔）",
				Type:        "text",
				Advanced:    true,
				Placeholder: "13800138000,13900139000",
				HelpText:    "推送消息时自动 @ 对应群成员（需填钉钉绑定手机号）",
			},
			{
				Key:         "atAllEvents",
				Label:       "触发 @所有人 的事件列表（可选，逗号分隔）",
				Type:        "text",
				Advanced:    true,
				Placeholder: "decision.overdue,entity.released",
				HelpText:    "仅命中列表内的关键事件时 @所有人，留空则从不 @所有人",
			},
			{
				Key:          "allowAgentNotify",
				Label:        "允许智能体通过 MCP 向钉钉群发送播报",
				Type:         "boolean",
				Advanced:     true,
				DefaultValue: "false",
				HelpText:     "默认关闭；开启后智能体可在 Agent 处理节点调用 send_group_notice 发送阶段性进展",
			},
			{
				Key:      "signingSecret",
				Label:    "插件通信签名密钥（可选）",
				Type:     "password",
				Secret:   true,
				Advanced: true,
				HelpText: "与插件服务环境变量 SIGNING_SECRET 保持一致以启用 NexusWork 宿主双向 HMAC-SHA256 验签",
			},
		},
		Actions: []ActionSpec{
			{
				ActionKey:   "push_entity_update",
				DisplayName: "推送当前进展到钉钉群",
				Description: "将当前事项编号、标题、所处阶段与可选附言即时播报到绑定的钉钉群",
				Danger:      false,
				Params: []ActionParamSpec{
					{
						Key:         "remark",
						Label:       "播报附言（可选）",
						Type:        "text",
						Placeholder: "例如：已完成灰度验证，请相关同学关注",
					},
					{
						Key:          "atAll",
						Label:        "是否 @所有人",
						Type:         "boolean",
						DefaultValue: "false",
					},
				},
			},
		},
		MCPTools: []MCPToolSpec{
			{
				Name:                "send_group_notice",
				Description:         "向当前工作空间关联的钉钉群发送结构化进展播报（自动标注 AI 协同播报来源与事项编号）",
				EntityScoped:        true,
				ReadOnly:            false,
				Danger:              true,
				AllowAgentConfigKey: "allowAgentNotify",
				InputSchema: map[string]any{
					"type":     "object",
					"required": []string{"title", "content"},
					"properties": map[string]any{
						"title": map[string]any{
							"type":        "string",
							"description": "播报标题（建议简明扼要，不超过 40 字）",
						},
						"content": map[string]any{
							"type":        "string",
							"description": "Markdown 格式播报正文",
						},
						"at_mobiles": map[string]any{
							"type":        "string",
							"description": "可选，需 @ 提醒的手机号列表（逗号分隔）",
						},
					},
				},
			},
		},
	}
}
