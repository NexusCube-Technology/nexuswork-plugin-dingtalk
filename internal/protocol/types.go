package protocol

// ---------- NexusWork HTTP Plugin Protocol v1 强类型契约 ----------

type ConfigFieldOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type ConfigFieldSpec struct {
	Key          string              `json:"key"`
	Label        string              `json:"label"`
	Type         string              `json:"type"`
	Required     bool                `json:"required,omitempty"`
	Secret       bool                `json:"secret,omitempty"`
	Advanced     bool                `json:"advanced,omitempty"`
	DefaultValue string              `json:"defaultValue,omitempty"`
	Placeholder  string              `json:"placeholder,omitempty"`
	HelpText     string              `json:"helpText,omitempty"`
	Options      []ConfigFieldOption `json:"options,omitempty"`
}

type ActionParamSpec struct {
	Key          string              `json:"key"`
	Label        string              `json:"label"`
	Type         string              `json:"type"`
	Required     bool                `json:"required,omitempty"`
	DefaultValue string              `json:"defaultValue,omitempty"`
	Placeholder  string              `json:"placeholder,omitempty"`
	HelpText     string              `json:"helpText,omitempty"`
	Options      []ConfigFieldOption `json:"options,omitempty"`
}

type ActionSpec struct {
	ActionKey           string            `json:"actionKey"`
	DisplayName         string            `json:"displayName"`
	Description         string            `json:"description"`
	Danger              bool              `json:"danger,omitempty"`
	AllowAgentConfigKey string            `json:"allowAgentConfigKey,omitempty"`
	Params              []ActionParamSpec `json:"params,omitempty"`
}

type MCPToolSpec struct {
	Name                string         `json:"name"`
	Description         string         `json:"description"`
	InputSchema         map[string]any `json:"inputSchema,omitempty"`
	EntityScoped        bool           `json:"entityScoped,omitempty"`
	ReadOnly            bool           `json:"readOnly,omitempty"`
	Danger              bool           `json:"danger,omitempty"`
	AllowAgentConfigKey string         `json:"allowAgentConfigKey,omitempty"`
}

type RuntimeSpec struct {
	Type        string            `json:"type"`
	Image       string            `json:"image,omitempty"`
	Port        int               `json:"port,omitempty"`
	HealthPath  string            `json:"healthPath,omitempty"`
	CPULimit    string            `json:"cpuLimit,omitempty"`
	MemoryLimit string            `json:"memoryLimit,omitempty"`
	Env         map[string]string `json:"env,omitempty"`
}

type Manifest struct {
	Key                   string            `json:"key"`
	DisplayName           string            `json:"displayName"`
	Category              string            `json:"category"`
	CategoryLabel         string            `json:"categoryLabel"`
	Description           string            `json:"description"`
	Author                string            `json:"author"`
	Version               string            `json:"version"`
	HomepageURL           string            `json:"homepageUrl,omitempty"`
	EndpointURL           string            `json:"endpointUrl"`
	Runtime               *RuntimeSpec      `json:"runtime,omitempty"`
	Tags                  []string          `json:"tags,omitempty"`
	ReadmeMarkdown        string            `json:"readmeMarkdown,omitempty"`
	Traits                []string          `json:"traits"`
	SupportsMultiInstance bool              `json:"supportsMultiInstance"`
	ConfigSchema          []ConfigFieldSpec `json:"configSchema"`
	Actions               []ActionSpec      `json:"actions,omitempty"`
	MCPTools              []MCPToolSpec     `json:"mcpTools,omitempty"`
}

// ---------- 入站请求载荷 ----------

type HealthRequest struct {
	PluginKey string            `json:"pluginKey"`
	Workspace string            `json:"workspace"`
	Instance  string            `json:"instance"`
	Config    map[string]string `json:"config"`
}

type NotifyMessage struct {
	EventType     string         `json:"eventType"`
	WorkspaceSlug string         `json:"workspaceSlug"`
	WorkspaceName string         `json:"workspaceName,omitempty"`
	EntityCode    string         `json:"entityCode,omitempty"`
	Title         string         `json:"title"`
	Body          string         `json:"body"`
	URL           string         `json:"url,omitempty"`
	WebURL        string         `json:"webUrl,omitempty"`
	Meta          map[string]any `json:"meta,omitempty"`
}

type NotifyRequest struct {
	PluginKey string            `json:"pluginKey"`
	Workspace string            `json:"workspace"`
	Instance  string            `json:"instance,omitempty"`
	Message   NotifyMessage     `json:"message"`
	Config    map[string]string `json:"config"`
}

type EntityContext struct {
	EntityID      string         `json:"entityId,omitempty"`
	EntityCode    string         `json:"entityCode"`
	TypeKey       string         `json:"typeKey,omitempty"`
	Title         string         `json:"title,omitempty"`
	Status        string         `json:"status,omitempty"`
	CurrentNodeID string         `json:"currentNodeId,omitempty"`
	WebURL        string         `json:"webUrl,omitempty"`
	Attributes    map[string]any `json:"attributes,omitempty"`
}

type ActionRequest struct {
	PluginKey string            `json:"pluginKey"`
	Workspace string            `json:"workspace"`
	Entity    EntityContext     `json:"entity"`
	ActionKey string            `json:"actionKey"`
	Params    map[string]string `json:"params"`
	Config    map[string]string `json:"config"`
}

type MCPToolRequest struct {
	PluginKey string            `json:"pluginKey"`
	Workspace string            `json:"workspace"`
	Entity    EntityContext     `json:"entity"`
	ToolName  string            `json:"toolName"`
	Arguments map[string]any    `json:"arguments"`
	Config    map[string]string `json:"config"`
}
