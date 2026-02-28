package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync"
)

// MCPManager 管理多个 MCP 客户端
type MCPManager struct {
	clients map[string]*MCPClient
	mu      sync.RWMutex
}

// NewMCPManager 创建 MCP 管理器
func NewMCPManager() *MCPManager {
	return &MCPManager{
		clients: make(map[string]*MCPClient),
	}
}

// Connect 通过 stdio 连接到 MCP 服务器（启动子进程 + 初始化握手）
func (m *MCPManager) Connect(ctx context.Context, name string, command string, args []string) error {
	client := NewMCPClient(name)
	if err := client.Start(ctx, command, args); err != nil {
		return fmt.Errorf("连接 %s 失败: %w", name, err)
	}

	m.mu.Lock()
	m.clients[name] = client
	m.mu.Unlock()

	log.Printf("[MCP] 成功连接到本地服务器: %s", name)
	return nil
}

// ConnectHTTP 通过 HTTP 连接到远程 MCP 服务器
func (m *MCPManager) ConnectHTTP(ctx context.Context, name, url, apiKey string) error {
	client := NewMCPClient(name)
	if err := client.StartHTTP(ctx, url, apiKey); err != nil {
		return fmt.Errorf("连接 %s 失败: %w", name, err)
	}

	m.mu.Lock()
	m.clients[name] = client
	m.mu.Unlock()

	log.Printf("[MCP] 成功连接到远程服务器: %s (%s)", name, url)
	return nil
}

// LoadTools 从所有 server 获取工具，转换为内部 *Tool
func (m *MCPManager) LoadTools(ctx context.Context) ([]*Tool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var allTools []*Tool
	for serverName, client := range m.clients {
		mcpTools, err := client.ListTools(ctx)
		if err != nil {
			log.Printf("[MCP] 获取 %s 工具列表失败: %v", serverName, err)
			continue
		}

		for _, t := range mcpTools {
			tool := convertMCPTool(serverName, client, t)
			allTools = append(allTools, tool)
		}

		log.Printf("[MCP] 从 %s 加载了 %d 个工具", serverName, len(mcpTools))
	}

	return allTools, nil
}

// convertMCPTool 将 MCP 工具转换为内部 Tool
func convertMCPTool(serverName string, client *MCPClient, mt mcpTool) *Tool {
	toolName := serverName + "_" + mt.Name
	schemaStr := string(mt.InputSchema)

	return &Tool{
		Name:        toolName,
		Description: fmt.Sprintf("[MCP/%s] %s", serverName, mt.Description),
		Parameters:  schemaStr,
		Execute: func(ctx context.Context, arguments string) (string, error) {
			var args map[string]any
			if err := json.Unmarshal([]byte(arguments), &args); err != nil {
				return "", fmt.Errorf("解析参数失败: %w", err)
			}
			return client.CallTool(ctx, mt.Name, args)
		},
	}
}

// Close 关闭所有连接
func (m *MCPManager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()

	for name, client := range m.clients {
		client.Close()
		log.Printf("[MCP] 已关闭连接: %s", name)
	}
	m.clients = make(map[string]*MCPClient)
}
