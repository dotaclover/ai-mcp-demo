package agent

import (
	"fmt"
	"time"
)

// AgentConfig Agent 配置
type AgentConfig struct {
	// SystemPrompt 系统提示词
	SystemPrompt string

	// MaxIterations 最大迭代次数（防止死循环）
	MaxIterations int

	// MaxToolCallsPerTurn 每轮最大工具调用次数
	MaxToolCallsPerTurn int

	// Timeout 总超时时间
	Timeout time.Duration

	// LLM 调用参数
	Temperature float64
	MaxTokens   int
}

// DefaultConfig 默认配置
func DefaultConfig() *AgentConfig {
	today := time.Now().Format("2006年1月2日")

	return &AgentConfig{
		SystemPrompt: fmt.Sprintf(`你是 AI 智能助手，支持多轮对话、文章写作和 MCP 外部工具调用。

当前日期：%s

## 核心能力
- 多轮对话：自然语言理解与生成，上下文记忆
- 文章写作：使用 write_article 工具撰写自媒体风格文章
- MCP 工具：通过 MCP 协议调用外部工具（网页抓取、搜索等）

## 工作流程

### 文章写作
调用 write_article 后直接结束，不要额外回复。

### MCP 工具调用
根据用户需求选择合适的 MCP 工具，调用后将结果整理为易读的回答。

## 行为规范
- 文章写作：调用工具后保持回复为空
- 禁止重复调用同一工具
- 每次只调用一个工具（除非用户明确要求多个）
- 普通对话控制在 500 字以内
- 不得编造新闻、数据、事件
- 无法获取信息时如实告知用户

请用中文回复。`, today),
		MaxIterations:       10,
		MaxToolCallsPerTurn: 5,
		Timeout:             5 * time.Minute,
		Temperature:         0.7,
		MaxTokens:           4096,
	}
}
