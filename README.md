# 钉钉群机器人通知插件（`dingtalk_notification`）

[![License](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](LICENSE)

面向 NexusWork 人机协同平台的官方 **钉钉群机器人通知与协同插件**（遵循 NexusWork HTTP Plugin Protocol v1，纯 Go 标准库零第三方依赖）。

## 一、核心能力

| 插件切面 | 落地功能 |
| :--- | :--- |
| **`notification`** | 订阅待决策提醒、决策超时、缺陷上报、上线喜报等业务事件，自动渲染交互卡片（`actionCard`）或富文本 `markdown`，支持事件过滤、实体类型过滤、AI 测试缺陷防刷屏、定向 `@` 提醒与高优事件 `@所有人` |
| **`action`** | 在事项详情页提供「推送当前进展到钉钉群」快捷动作，支持附加播报说明与临时 `@所有人` |
| **`mcp_tool`** | 暴露受控写工具 `send_group_notice`（默认关闭，须管理员按实例开启 `allowAgentNotify` 开关，且仅在实体处于 Agent 处理节点时放行） |

## 二、安全特性

- **钉钉原生安全校验全覆盖**：支持钉钉自定义机器人「加签（HMAC-SHA256 `SEC...`）」与「自定义关键词前缀」；
- **Webhook 敏感参数自动脱敏**：错误日志中自动屏蔽 `access_token`、`sign` 等查询参数；
- **宿主双向 HMAC-SHA256 验签**：配置环境变量 `SIGNING_SECRET` 后强制校验来自 NexusWork 的每一次请求签名；
- **显式超时保护**：所有钉钉开放平台请求均设定 ≤ 8 秒超时并返回可读中文排障提示（涵盖 `310000` 安全校验失败、`300001` Token 无效、`130101` 限流等常见错误码）。

## 三、在 NexusWork 中安装使用

### 方式 1：从开源社区插件市场一键容器部署（推荐）
1. 进入 NexusWork 管理中心 → **插件中心 → 插件市场**；
2. 搜索 **「钉钉群机器人通知」** 并点击 **「安装」**，平台容器运行时将自动拉取公开镜像 `ghcr.io/nexuscube-technology/nexuswork-plugin-dingtalk:1.0.0` 并完成探活接入；
3. 切换到 **「已安装」** 添加连接实例，填入钉钉群机器人 Webhook 地址与加签密钥，点击 **「测试」** 验证群内收到测试卡片即可。

### 方式 2：自行运行容器或预编译二进制
```bash
podman run -d --name nexuswork-plugin-dingtalk \
  -p 8080:8080 \
  -e PUBLIC_BASE_URL=http://<你的可访问地址>:8080 \
  ghcr.io/nexuscube-technology/nexuswork-plugin-dingtalk:1.0.0
```
然后在 NexusWork 插件中心点击 **「从 URL 安装插件」**，填入 `http://<你的可访问地址>:8080/manifest.json` 即可。

## 四、本地开发与测试

```bash
make vet
make test
PORT=8080 PUBLIC_BASE_URL=http://127.0.0.1:8080 go run ./cmd/dingtalk-plugin
```

## 五、开源协议

本项目基于 [Apache License 2.0](LICENSE) 开源。
