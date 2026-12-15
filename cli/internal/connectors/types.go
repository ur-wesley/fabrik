package connectors

import "encoding/json"

type DiscoveredServer struct {
	Env        map[string]string `json:"env,omitempty"`
	Headers    map[string]string `json:"headers,omitempty"`
	Name       string            `json:"name"`
	Transport  string            `json:"transport"`
	Source     string            `json:"source"`
	ConfigPath string            `json:"config_path,omitempty"`
	URL        string            `json:"url,omitempty"`
	Command    []string          `json:"command,omitempty"`
	Enabled    bool              `json:"enabled"`
	RepoLocal  bool              `json:"repo_local,omitempty"`
}

type MCPTool struct {
	Name        string          `json:"name"`
	Title       string          `json:"title,omitempty"`
	Description string          `json:"description"`
	ResourceURI string          `json:"resource_uri,omitempty"`
	InputSchema json.RawMessage `json:"input_schema"`
	ReadOnly    bool            `json:"read_only,omitempty"`
	Destructive bool            `json:"destructive,omitempty"`
}

type MCPToolResult struct {
	StructuredContent any            `json:"structured_content,omitempty"`
	Meta              map[string]any `json:"_meta,omitempty"`
	ResourceURI       string         `json:"resource_uri,omitempty"`
	Content           []MCPContent   `json:"content"`
	IsError           bool           `json:"is_error"`
}

type MCPContent struct {
	Resource *MCPResourceContent `json:"resource,omitempty"`
	Type     string              `json:"type"`
	Text     string              `json:"text,omitempty"`
	MIMEType string              `json:"mime_type,omitempty"`
	Data     string              `json:"data,omitempty"`
	URI      string              `json:"uri,omitempty"`
}

type MCPResource struct {
	URI         string `json:"uri"`
	Name        string `json:"name"`
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
	MIMEType    string `json:"mime_type,omitempty"`
}

type MCPResourceContent struct {
	URI        string `json:"uri"`
	MIMEType   string `json:"mime_type,omitempty"`
	Text       string `json:"text,omitempty"`
	BlobBase64 string `json:"blob_base64,omitempty"`
}

// ShellRTKOptions configures optional rtk PATH injection and command rewriting for RunShell.
type ShellRTKOptions struct {
	Bin          string `json:"bin"`
	Enabled      bool   `json:"enabled"`
	AutoRewrite  bool   `json:"auto_rewrite"`
	UltraCompact bool   `json:"ultra_compact"`
}

type ShellRequest struct {
	Env     map[string]string          `json:"env"`
	Vars    map[string]string          `json:"vars"`
	RTK     *ShellRTKOptions           `json:"rtk,omitempty"`
	OnChunk func(stream, chunk string) `json:"-"`
	Dir     string                     `json:"dir"`
	Command string                     `json:"command"`
	Timeout int                        `json:"timeout_seconds"`
	// Trusted skips shell escaping of interpolated vars for shell-mode
	// templates. Direct templates always stay argv-isolated regardless.
	Trusted bool `json:"trusted,omitempty"`
}

type ShellResult struct {
	Stdout   string `json:"stdout"`
	Stderr   string `json:"stderr"`
	ExitCode int    `json:"exit_code"`
}

type HTTPRequest struct {
	Headers map[string]string `json:"headers"`
	Vars    map[string]string `json:"vars"`
	Method  string            `json:"method"`
	URL     string            `json:"url"`
	Body    string            `json:"body"`
	Timeout int               `json:"timeout_seconds"`
}

type HTTPResult struct {
	Body       string `json:"body"`
	StatusCode int    `json:"status_code"`
}
