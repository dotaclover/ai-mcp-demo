package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"sync"
	"time"

	"agent-demo/agent"
)

const maxMessages = 100

// Session 内存会话
type Session struct {
	ID       string          `json:"id"`
	Messages []agent.Message `json:"messages"`
	Created  time.Time       `json:"created_at"`
}

var sessions sync.Map

func newID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// Handler HTTP 处理器
type Handler struct {
	mcpManager *agent.MCPManager
	mcpEnabled bool
}

// NewHandler 创建 Handler
func NewHandler() *Handler {
	// 创建 MCP 管理器
	mcpManager := agent.NewMCPManager()
	mcpEnabled := false

	// 尝试加载 MCP 配置
	if err := loadMCPConfig(mcpManager); err != nil {
		log.Printf("[MCP] MCP not enabled: %v", err)
	} else {
		mcpEnabled = true
		log.Printf("[MCP] MCP 已启用")
	}

	return &Handler{
		mcpManager: mcpManager,
		mcpEnabled: mcpEnabled,
	}
}

// loadMCPConfig 加载 MCP 配置并连接服务器
func loadMCPConfig(manager *agent.MCPManager) error {
	data, err := os.ReadFile("mcp.json")
	if err != nil {
		return fmt.Errorf("读取 mcp.json 失败: %w", err)
	}

	var config struct {
		MCPServers map[string]struct {
			// stdio 模式
			Command string   `json:"command"`
			Args    []string `json:"args"`
			// HTTP 模式
			URL    string `json:"url"`
			APIKey string `json:"apiKey"`
			// 通用
			Description string `json:"description"`
			Disabled    bool   `json:"disabled"`
		} `json:"mcpServers"`
	}

	if err := json.Unmarshal(data, &config); err != nil {
		return fmt.Errorf("解析 mcp.json 失败: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	connectedCount := 0
	for name, server := range config.MCPServers {
		if server.Disabled {
			log.Printf("[MCP] 跳过已禁用的服务器: %s", name)
			continue
		}

		if server.URL != "" {
			// HTTP 远程模式
			log.Printf("[MCP] 正在连接到远程服务器 %s (%s)...", name, server.URL)
			if err := manager.ConnectHTTP(ctx, name, server.URL, server.APIKey); err != nil {
				log.Printf("[MCP] 连接 %s 失败: %v", name, err)
				continue
			}
		} else if server.Command != "" {
			// stdio 本地模式
			log.Printf("[MCP] 正在启动本地服务器 %s...", name)
			if err := manager.Connect(ctx, name, server.Command, server.Args); err != nil {
				log.Printf("[MCP] 连接 %s 失败: %v", name, err)
				continue
			}
		} else {
			log.Printf("[MCP] 跳过无效配置: %s（需要 command 或 url）", name)
			continue
		}
		connectedCount++
	}

	if connectedCount == 0 {
		return fmt.Errorf("没有成功连接任何 MCP 服务器")
	}

	log.Printf("[MCP] 成功连接 %d 个 MCP 服务器", connectedCount)
	return nil
}

// RegisterRoutes 注册路由
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/chat", h.handleChat)
	mux.HandleFunc("POST /api/reset", h.handleReset)
}

// chatRequest 聊天请求
type chatRequest struct {
	Message   string `json:"message"`
	LLMKey    string `json:"llm_key"`    // LLM API Key
	LLMBase   string `json:"llm_base"`   // LLM Base URL
	LLMModel  string `json:"llm_model"`  // LLM 模型名
	SessionID string `json:"session_id"`
}

// chatResponse 聊天响应
type chatResponse struct {
	SessionID string          `json:"session_id"`
	Messages  []agent.Message `json:"messages"`
}

func (h *Handler) handleChat(w http.ResponseWriter, r *http.Request) {
	var req chatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "无效的请求"})
		return
	}
	if req.Message == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "消息不能为空"})
		return
	}
	if req.LLMKey == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请提供 LLM API Key"})
		return
	}
	if req.LLMBase == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请提供 LLM Base URL"})
		return
	}
	if req.LLMModel == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请提供 LLM 模型名"})
		return
	}

	// 获取或创建会话
	var session *Session
	if req.SessionID != "" {
		if v, ok := sessions.Load(req.SessionID); ok {
			session = v.(*Session)
		}
	}
	if session == nil {
		session = &Session{
			ID:      newID(),
			Created: time.Now(),
		}
	}

	// 创建 LLM Provider（使用独立的 LLM 配置）
	provider := agent.NewOpenAIProvider(agent.OpenAIProviderConfig{
		Name:    "llm",
		APIURL:  req.LLMBase + "/chat/completions",
		APIKey:  req.LLMKey,
		Model:   req.LLMModel,
		Timeout: 120 * time.Second,
	})

	// 创建工具注册表
	registry := agent.NewToolRegistry()
	RegisterTools(registry, req.LLMKey, req.LLMBase, req.LLMModel)

	// 加载 MCP 工具（如果启用）
	if h.mcpEnabled {
		mcpTools, err := h.mcpManager.LoadTools(context.Background())
		if err != nil {
			log.Printf("[MCP] 获取 MCP 工具失败: %v", err)
		} else {
			for _, tool := range mcpTools {
				registry.Register(tool)
			}
			log.Printf("[MCP] 加载了 %d 个 MCP 工具", len(mcpTools))
		}
	}

	// 构建历史消息（排除 system）
	userMsg := agent.Message{
		ID:        newID(),
		Role:      agent.RoleUser,
		Content:   req.Message,
		CreatedAt: time.Now(),
	}
	historyMessages := make([]agent.Message, 0, len(session.Messages)+1)
	for _, m := range session.Messages {
		if m.Role != agent.RoleSystem {
			historyMessages = append(historyMessages, m)
		}
	}
	historyMessages = append(historyMessages, userMsg)

	// 设置 SSE 响应头
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming not supported", http.StatusInternalServerError)
		return
	}

	// 发送初始 SessionID
	sessionID := session.ID
	fmt.Fprintf(w, "event: session\ndata: %s\n\n", sessionID)
	flusher.Flush()

	// 运行 Agent
	toolCount := len(registry.List())
	ag := agent.New(provider, registry, nil)
	result, err := ag.Run(context.Background(), historyMessages, func(m agent.Message) {
		if m.Role != agent.RoleSystem {
			data, _ := json.Marshal(m)
			fmt.Fprintf(w, "event: message\ndata: %s\n\n", string(data))
			flusher.Flush()
		}
	})

	if err != nil {
		log.Printf("[Chat] Agent error: %v", err)
		errMsg := map[string]string{"error": fmt.Sprintf("Agent 错误: %v", err)}
		data, _ := json.Marshal(errMsg)
		fmt.Fprintf(w, "event: error\ndata: %s\n\n", string(data))
		flusher.Flush()
	}

	// 发送 token 统计
	if result != nil {
		stats := map[string]int{
			"prompt_tokens":     result.PromptTokens,
			"completion_tokens": result.CompletionTokens,
			"tool_count":        toolCount,
			"iterations":        result.Iterations,
		}
		data, _ := json.Marshal(stats)
		fmt.Fprintf(w, "event: stats\ndata: %s\n\n", string(data))
		flusher.Flush()
	}

	// 提取并保存最终消息（跳过 system）
	var newMessages []agent.Message
	if result != nil {
		for _, m := range result.Messages {
			if m.Role != agent.RoleSystem {
				newMessages = append(newMessages, m)
			}
		}
	}

	// 保留最近 maxMessages 条
	if len(newMessages) > maxMessages {
		newMessages = newMessages[len(newMessages)-maxMessages:]
	}

	session.Messages = newMessages
	sessions.Store(session.ID, session)

	// 发送结束标识
	fmt.Fprintf(w, "event: done\ndata: {}\n\n")
	flusher.Flush()
}

func (h *Handler) handleReset(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SessionID string `json:"session_id"`
	}
	json.NewDecoder(r.Body).Decode(&req)
	if req.SessionID != "" {
		sessions.Delete(req.SessionID)
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "已重置"})
}

func writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}
