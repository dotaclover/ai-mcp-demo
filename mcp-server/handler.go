package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"
)

// Config MCP Server 配置
type Config struct {
	MCPAPIKey  string // 客户端鉴权 Key
	ArkKey     string // 火山引擎 API Key
	ArkBaseURL string // 火山引擎 Base URL
	ImageModel string // 图片模型
	VideoModel string // 视频模型
}

// MCPHandler MCP 协议处理器
type MCPHandler struct {
	config Config
	tools  []mcpToolDef
}

type mcpToolDef struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
	Execute     func(ctx context.Context, args map[string]any) (string, error)
}

// JSON-RPC 2.0
type jsonRPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type jsonRPCResponse struct {
	JSONRPC string      `json:"jsonrpc"`
	ID      any         `json:"id,omitempty"`
	Result  interface{} `json:"result,omitempty"`
	Error   *rpcError   `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// NewMCPHandler 创建 MCP Handler 并注册工具
func NewMCPHandler(config Config) *MCPHandler {
	h := &MCPHandler{config: config}
	h.registerTools()
	return h
}

func (h *MCPHandler) registerTools() {
	h.tools = []mcpToolDef{
		{
			Name:        "generate_image",
			Description: "AI 文生图，根据文字描述生成图片。宽x高像素总数不低于 3686400。常见尺寸：16:9→2560x1440, 1:1→1920x1920, 9:16→1440x2560",
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"prompt": {"type": "string", "description": "图片描述（必填）"},
					"width": {"type": "integer", "description": "宽度像素，默认 2560"},
					"height": {"type": "integer", "description": "高度像素，默认 1440"},
					"guidance_scale": {"type": "number", "description": "引导系数 1-10，默认 3.0（仅部分模型支持，5.0 不支持）"}
				},
				"required": ["prompt"]
			}`),
			Execute: func(ctx context.Context, args map[string]any) (string, error) {
				prompt, _ := args["prompt"].(string)
				width := intVal(args["width"], 2560)
				height := intVal(args["height"], 1440)
				guidanceScale := floatVal(args["guidance_scale"], 0)
				size := fmt.Sprintf("%dx%d", width, height)

				resp, err := CallImageGeneration(h.config.ArkKey, h.config.ArkBaseURL, h.config.ImageModel, prompt, size, guidanceScale)
				if err != nil {
					return "", err
				}

				result, _ := json.Marshal(map[string]interface{}{
					"image_url": resp.URL,
					"prompt":    prompt,
					"size":      size,
					"message":   "图片生成成功",
				})
				return string(result), nil
			},
		},
		{
			Name:        "generate_video",
			Description: "AI 文生视频（异步），提交后返回任务ID，需用 query_video_task 查询进度。可选提供首帧图片 URL。",
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"prompt": {"type": "string", "description": "视频描述（必填）"},
					"image_url": {"type": "string", "description": "首帧图片URL（可选，图生视频）"},
					"duration": {"type": "integer", "description": "时长秒数，默认 5"}
				},
				"required": ["prompt"]
			}`),
			Execute: func(ctx context.Context, args map[string]any) (string, error) {
				prompt, _ := args["prompt"].(string)
				imageURL, _ := args["image_url"].(string)
				duration := intVal(args["duration"], 0)

				content := []interface{}{
					map[string]interface{}{"type": "text", "text": prompt},
				}
				if imageURL != "" {
					content = append(content, map[string]interface{}{
						"type":      "image_url",
						"image_url": map[string]string{"url": imageURL},
					})
				}

				resp, err := CallVideoGeneration(h.config.ArkKey, h.config.ArkBaseURL, h.config.VideoModel, content, duration)
				if err != nil {
					return "", err
				}

				result, _ := json.Marshal(map[string]interface{}{
					"task_id": resp.TaskID,
					"status":  resp.Status,
					"prompt":  prompt,
					"message": "视频生成任务已提交，请使用 query_video_task 查询进度",
				})
				return string(result), nil
			},
		},
		{
			Name:        "query_video_task",
			Description: "查询视频生成任务进度，自动轮询直到完成或超时（3分钟）。",
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"task_id": {"type": "string", "description": "视频任务ID（必填）"}
				},
				"required": ["task_id"]
			}`),
			Execute: func(ctx context.Context, args map[string]any) (string, error) {
				taskID, _ := args["task_id"].(string)
				if taskID == "" {
					return "", fmt.Errorf("task_id 不能为空")
				}

				maxWait := 3 * time.Minute
				interval := 10 * time.Second
				start := time.Now()

				for {
					resp, err := CallVideoQuery(h.config.ArkKey, h.config.ArkBaseURL, taskID)
					if err != nil {
						return "", err
					}

					if resp.Status == "succeeded" || resp.Status == "failed" {
						resultMap := map[string]interface{}{
							"task_id": resp.TaskID,
							"status":  resp.Status,
						}
						if resp.URL != "" {
							resultMap["video_url"] = resp.URL
						}
						if resp.Error != "" {
							resultMap["error"] = resp.Error
						}
						result, _ := json.Marshal(resultMap)
						return string(result), nil
					}

					if time.Since(start) >= maxWait {
						result, _ := json.Marshal(map[string]interface{}{
							"task_id": resp.TaskID,
							"status":  resp.Status,
							"message": "已等待3分钟仍未完成，请稍后再查询",
						})
						return string(result), nil
					}

					log.Printf("[MCP] 视频任务 %s 状态: %s，%ds 后重试", taskID, resp.Status, int(interval.Seconds()))
					select {
					case <-ctx.Done():
						return "", fmt.Errorf("查询被取消")
					case <-time.After(interval):
					}
				}
			},
		},
	}
}

// HandleMCP 处理 MCP JSON-RPC 请求
func (h *MCPHandler) HandleMCP(w http.ResponseWriter, r *http.Request) {
	// 鉴权
	auth := r.Header.Get("Authorization")
	if auth != "Bearer "+h.config.MCPAPIKey {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	var req jsonRPCRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeRPCError(w, nil, -32700, "Parse error")
		return
	}

	log.Printf("[MCP] 收到请求: method=%s id=%v", req.Method, req.ID)

	switch req.Method {
	case "initialize":
		h.handleInitialize(w, req)
	case "notifications/initialized":
		w.WriteHeader(http.StatusNoContent)
	case "tools/list":
		h.handleToolsList(w, req)
	case "tools/call":
		h.handleToolsCall(w, r, req)
	default:
		writeRPCError(w, req.ID, -32601, fmt.Sprintf("Method not found: %s", req.Method))
	}
}

func (h *MCPHandler) handleInitialize(w http.ResponseWriter, req jsonRPCRequest) {
	writeRPCResult(w, req.ID, map[string]interface{}{
		"protocolVersion": "2024-11-05",
		"serverInfo": map[string]string{
			"name":    "ai-media-mcp-server",
			"version": "1.0.0",
		},
		"capabilities": map[string]interface{}{
			"tools": map[string]bool{"listChanged": false},
		},
	})
}

func (h *MCPHandler) handleToolsList(w http.ResponseWriter, req jsonRPCRequest) {
	tools := make([]map[string]interface{}, len(h.tools))
	for i, t := range h.tools {
		tools[i] = map[string]interface{}{
			"name":        t.Name,
			"description": t.Description,
			"inputSchema": t.InputSchema,
		}
	}
	writeRPCResult(w, req.ID, map[string]interface{}{"tools": tools})
}

func (h *MCPHandler) handleToolsCall(w http.ResponseWriter, r *http.Request, req jsonRPCRequest) {
	var params struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	}
	if err := json.Unmarshal(req.Params, &params); err != nil {
		writeRPCError(w, req.ID, -32602, "Invalid params")
		return
	}

	// 找工具
	var tool *mcpToolDef
	for i := range h.tools {
		if h.tools[i].Name == params.Name {
			tool = &h.tools[i]
			break
		}
	}
	if tool == nil {
		writeRPCError(w, req.ID, -32602, fmt.Sprintf("Unknown tool: %s", params.Name))
		return
	}

	log.Printf("[MCP] 调用工具: %s args=%v", params.Name, params.Arguments)

	// 执行
	result, err := tool.Execute(r.Context(), params.Arguments)
	if err != nil {
		log.Printf("[MCP] 工具 %s 执行失败: %v", params.Name, err)
		writeRPCResult(w, req.ID, map[string]interface{}{
			"content": []map[string]string{{"type": "text", "text": err.Error()}},
			"isError": true,
		})
		return
	}

	log.Printf("[MCP] 工具 %s 执行成功", params.Name)
	writeRPCResult(w, req.ID, map[string]interface{}{
		"content": []map[string]string{{"type": "text", "text": result}},
	})
}

func writeRPCResult(w http.ResponseWriter, id any, result interface{}) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(jsonRPCResponse{
		JSONRPC: "2.0",
		ID:      id,
		Result:  result,
	})
}

func writeRPCError(w http.ResponseWriter, id any, code int, message string) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(jsonRPCResponse{
		JSONRPC: "2.0",
		ID:      id,
		Error:   &rpcError{Code: code, Message: message},
	})
}

func intVal(v any, def int) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	}
	return def
}

func floatVal(v any, def float64) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	}
	return def
}
