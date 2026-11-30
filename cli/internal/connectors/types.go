package connectors

import "encoding/json"

type DiscoveredServer struct {
	Name      string            `json:"name"`
	Transport string            `json:"transport"`
	Source    string            `json:"source"`
	Command   []string          `json:"command,omitempty"`
	URL       string            `json:"url,omitempty"`
	Env       map[string]string `json:"env,omitempty"`
	Headers   map[string]string `json:"headers,omitempty"`
	Enabled   bool              `json:"enabled"`
}

type MCPTool struct {
	Name        string          `json:"name"`
	Title       string          `json:"title,omitempty"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"input_schema"`
	ReadOnly    bool            `json:"read_only,omitempty"`
	Destructive bool            `json:"destructive,omitempty"`
	ResourceURI string          `json:"resource_uri,omitempty"`
}

type MCPToolResult struct {
	Content           []MCPContent `json:"content"`
	StructuredContent any          `json:"structured_content,omitempty"`
	IsError           bool         `json:"is_error"`
}

type MCPContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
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

type ShellRequest struct {
	Dir     string            `json:"dir"`
	Command string            `json:"command"`
	Timeout int               `json:"timeout_seconds"`
	Env     map[string]string `json:"env"`
	Vars    map[string]string `json:"vars"`
}

type ShellResult struct {
	ExitCode int    `json:"exit_code"`
	Stdout   string `json:"stdout"`
	Stderr   string `json:"stderr"`
}

type HTTPRequest struct {
	Method  string            `json:"method"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers"`
	Body    string            `json:"body"`
	Timeout int               `json:"timeout_seconds"`
	Vars    map[string]string `json:"vars"`
}

type HTTPResult struct {
	StatusCode int    `json:"status_code"`
	Body       string `json:"body"`
}
