package agent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"time"
)

// JSON-RPC 2.0 请求/响应结构
type jsonRPCRequest struct {
	JSONRPC string      `json:"jsonrpc"`
	ID      int64       `json:"id"`
	Method  string      `json:"method"`
	Params  interface{} `json:"params,omitempty"`
}

type jsonRPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      int64           `json:"id"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *jsonRPCError   `json:"error,omitempty"`
}

type jsonRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *jsonRPCError) Error() string {
	return fmt.Sprintf("JSON-RPC error %d: %s", e.Code, e.Message)
}

// MCP 协议类型

type mcpInitializeParams struct {
	ProtocolVersion string            `json:"protocolVersion"`
	Capabilities    map[string]any    `json:"capabilities"`
	ClientInfo      mcpImplementation `json:"clientInfo"`
}

type mcpImplementation struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type mcpInitializeResult struct {
	ProtocolVersion string            `json:"protocolVersion"`
	ServerInfo      mcpImplementation `json:"serverInfo"`
	Capabilities    map[string]any    `json:"capabilities"`
}

type mcpTool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

type mcpToolsListResult struct {
	Tools []mcpTool `json:"tools"`
}

type mcpCallToolParams struct {
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments,omitempty"`
}

type mcpCallToolResult struct {
	Content []mcpContent `json:"content"`
	IsError bool         `json:"isError,omitempty"`
}

type mcpContent struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

// ---------- Transport 接口 ----------

// mcpTransport 传输层抽象
type mcpTransport interface {
	// RoundTrip 发送 JSON-RPC 请求，返回响应 Result 部分
	RoundTrip(ctx context.Context, req jsonRPCRequest) (*jsonRPCResponse, error)
	// Notify 发送通知（无 ID，无响应）
	Notify(method string) error
	// Close 关闭传输
	Close()
}

// ---------- stdio Transport ----------

type stdioTransport struct {
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	scanner *bufio.Scanner
	mu      sync.Mutex
	closed  bool
}

func newStdioTransport(ctx context.Context, command string, args []string) (*stdioTransport, error) {
	t := &stdioTransport{}
	t.cmd = exec.CommandContext(ctx, command, args...)
	t.cmd.Stderr = os.Stderr

	stdin, err := t.cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("获取 stdin 失败: %w", err)
	}
	t.stdin = stdin

	stdout, err := t.cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("获取 stdout 失败: %w", err)
	}
	t.scanner = bufio.NewScanner(stdout)
	t.scanner.Buffer(make([]byte, 0, 1024*1024), 1024*1024)

	if err := t.cmd.Start(); err != nil {
		return nil, fmt.Errorf("启动进程失败: %w", err)
	}

	return t, nil
}

func (t *stdioTransport) RoundTrip(ctx context.Context, req jsonRPCRequest) (*jsonRPCResponse, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.closed {
		return nil, fmt.Errorf("传输已关闭")
	}

	data, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("序列化请求失败: %w", err)
	}

	if _, err := fmt.Fprintf(t.stdin, "%s\n", data); err != nil {
		return nil, fmt.Errorf("发送请求失败: %w", err)
	}

	// 读取响应，跳过通知
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		if !t.scanner.Scan() {
			if err := t.scanner.Err(); err != nil {
				return nil, fmt.Errorf("读取响应失败: %w", err)
			}
			return nil, fmt.Errorf("进程已退出")
		}

		line := t.scanner.Bytes()
		if len(line) == 0 {
			continue
		}

		var resp jsonRPCResponse
		if err := json.Unmarshal(line, &resp); err != nil {
			continue
		}

		// 跳过通知
		if resp.ID == 0 && resp.Result == nil && resp.Error == nil {
			continue
		}
		if resp.ID != req.ID {
			continue
		}

		return &resp, nil
	}
}

func (t *stdioTransport) Notify(method string) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	notification := struct {
		JSONRPC string `json:"jsonrpc"`
		Method  string `json:"method"`
	}{
		JSONRPC: "2.0",
		Method:  method,
	}
	data, _ := json.Marshal(notification)
	_, err := fmt.Fprintf(t.stdin, "%s\n", data)
	return err
}

func (t *stdioTransport) Close() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return
	}
	t.closed = true
	if t.stdin != nil {
		t.stdin.Close()
	}
	if t.cmd != nil && t.cmd.Process != nil {
		t.cmd.Process.Kill()
		t.cmd.Wait()
	}
}

// ---------- HTTP Transport ----------

type httpTransport struct {
	url        string
	apiKey     string
	httpClient *http.Client
}

func newHTTPTransport(url, apiKey string) *httpTransport {
	return &httpTransport{
		url:        url,
		apiKey:     apiKey,
		httpClient: &http.Client{Timeout: 300 * time.Second},
	}
}

func (t *httpTransport) RoundTrip(ctx context.Context, req jsonRPCRequest) (*jsonRPCResponse, error) {
	data, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("序列化请求失败: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", t.url, bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("创建请求失败: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if t.apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+t.apiKey)
	}

	httpResp, err := t.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("HTTP 请求失败: %w", err)
	}
	defer httpResp.Body.Close()

	if httpResp.StatusCode == http.StatusNoContent {
		return &jsonRPCResponse{JSONRPC: "2.0", ID: req.ID}, nil
	}
	if httpResp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(httpResp.Body)
		return nil, fmt.Errorf("HTTP 错误 (status %d): %s", httpResp.StatusCode, string(body))
	}

	body, err := io.ReadAll(httpResp.Body)
	if err != nil {
		return nil, fmt.Errorf("读取响应失败: %w", err)
	}

	var resp jsonRPCResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("解析响应失败: %w", err)
	}

	return &resp, nil
}

func (t *httpTransport) Notify(method string) error {
	req := jsonRPCRequest{
		JSONRPC: "2.0",
		Method:  method,
	}
	data, _ := json.Marshal(req)

	httpReq, _ := http.NewRequest("POST", t.url, bytes.NewReader(data))
	httpReq.Header.Set("Content-Type", "application/json")
	if t.apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+t.apiKey)
	}

	resp, err := t.httpClient.Do(httpReq)
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}

func (t *httpTransport) Close() {
	// HTTP 无状态，无需清理
}

// ---------- MCPClient ----------

// MCPClient 管理单个 MCP server 连接
type MCPClient struct {
	name      string
	transport mcpTransport
	nextID    atomic.Int64
}

// NewMCPClient 创建 MCP 客户端
func NewMCPClient(name string) *MCPClient {
	return &MCPClient{name: name}
}

// Start 通过 stdio 启动子进程并完成初始化握手
func (c *MCPClient) Start(ctx context.Context, command string, args []string) error {
	t, err := newStdioTransport(ctx, command, args)
	if err != nil {
		return err
	}
	c.transport = t

	if err := c.initialize(ctx); err != nil {
		c.Close()
		return fmt.Errorf("MCP 初始化失败: %w", err)
	}
	return nil
}

// StartHTTP 通过 HTTP 连接远程 MCP Server 并完成初始化握手
func (c *MCPClient) StartHTTP(ctx context.Context, url, apiKey string) error {
	c.transport = newHTTPTransport(url, apiKey)

	if err := c.initialize(ctx); err != nil {
		c.Close()
		return fmt.Errorf("MCP 初始化失败: %w", err)
	}
	return nil
}

// initialize 执行 MCP 初始化握手
func (c *MCPClient) initialize(ctx context.Context) error {
	params := mcpInitializeParams{
		ProtocolVersion: "2024-11-05",
		Capabilities:    map[string]any{},
		ClientInfo: mcpImplementation{
			Name:    "ai-agent-demo",
			Version: "1.0.0",
		},
	}

	var result mcpInitializeResult
	if err := c.call(ctx, "initialize", params, &result); err != nil {
		return err
	}

	log.Printf("[MCP] %s 初始化成功: server=%s/%s, protocol=%s",
		c.name, result.ServerInfo.Name, result.ServerInfo.Version, result.ProtocolVersion)

	// 发送 initialized 通知
	return c.transport.Notify("notifications/initialized")
}

// ListTools 获取工具列表
func (c *MCPClient) ListTools(ctx context.Context) ([]mcpTool, error) {
	var result mcpToolsListResult
	if err := c.call(ctx, "tools/list", map[string]any{}, &result); err != nil {
		return nil, err
	}
	return result.Tools, nil
}

// CallTool 调用工具
func (c *MCPClient) CallTool(ctx context.Context, name string, arguments map[string]any) (string, error) {
	params := mcpCallToolParams{
		Name:      name,
		Arguments: arguments,
	}

	var result mcpCallToolResult
	if err := c.call(ctx, "tools/call", params, &result); err != nil {
		return "", err
	}

	if result.IsError {
		var errText string
		for _, c := range result.Content {
			if c.Type == "text" {
				errText += c.Text
			}
		}
		return "", fmt.Errorf("MCP 工具错误: %s", errText)
	}

	var text string
	for _, c := range result.Content {
		if c.Type == "text" {
			if text != "" {
				text += "\n"
			}
			text += c.Text
		}
	}

	if text == "" {
		return "工具执行成功（无文本输出）", nil
	}
	return text, nil
}

// Close 关闭连接
func (c *MCPClient) Close() {
	if c.transport != nil {
		c.transport.Close()
	}
}

// call 发送 JSON-RPC 请求并解析结果
func (c *MCPClient) call(ctx context.Context, method string, params interface{}, result interface{}) error {
	id := c.nextID.Add(1)
	req := jsonRPCRequest{
		JSONRPC: "2.0",
		ID:      id,
		Method:  method,
		Params:  params,
	}

	resp, err := c.transport.RoundTrip(ctx, req)
	if err != nil {
		return err
	}

	if resp.Error != nil {
		return resp.Error
	}

	if result != nil && resp.Result != nil {
		if err := json.Unmarshal(resp.Result, result); err != nil {
			return fmt.Errorf("解析结果失败: %w", err)
		}
	}

	return nil
}
