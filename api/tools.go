package api

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"agent-demo/agent"
)

// RegisterTools 注册工具到 registry
func RegisterTools(registry *agent.ToolRegistry, llmKey, llmBase, llmModel string) {
	// write_article
	registry.Register(agent.NewTool(
		"write_article",
		"自媒体文章写手，根据主题撰写 1000 字以内的自媒体风格文章。返回纯文本文章内容。",
		`{
			"type": "object",
			"properties": {
				"topic": {"type": "string", "description": "文章主题或标题（必填）"},
				"style": {"type": "string", "description": "写作风格，如：轻松幽默、专业严谨、情感共鸣、干货分享，默认轻松幽默"},
				"length": {"type": "string", "description": "字数要求，如 '200字', '200-500字'，默认 '300字左右'"},
				"keywords": {"type": "string", "description": "需要包含的关键词（可选，逗号分隔）"}
			},
			"required": ["topic"]
		}`,
		func(ctx context.Context, arguments string) (string, error) {
			var args struct {
				Topic    string `json:"topic"`
				Style    string `json:"style"`
				Length   string `json:"length"`
				Keywords string `json:"keywords"`
			}
			if err := json.Unmarshal([]byte(arguments), &args); err != nil {
				return "", fmt.Errorf("invalid arguments: %w", err)
			}

			style := args.Style
			if style == "" {
				style = "轻松幽默"
			}

			length := args.Length
			if length == "" {
				length = "300字左右"
			}

			prompt := fmt.Sprintf(`请围绕主题「%s」撰写一篇自媒体文章。
要求：
- 风格：%s
- 字数：%s
- 包含吸引人的标题
- 结构清晰，分段合理
- 适合社交媒体发布
- 只写一个内容，不要多个`, args.Topic, style, length)
			if args.Keywords != "" {
				prompt += fmt.Sprintf("\n- 自然融入关键词：%s", args.Keywords)
			}

			// 用 LLM 生成文章
			provider := agent.NewOpenAIProvider(agent.OpenAIProviderConfig{
				Name:    "llm-writer",
				APIURL:  llmBase + "/chat/completions",
				APIKey:  llmKey,
				Model:   llmModel,
				Timeout: 60 * time.Second,
			})

			msgs := []agent.Message{
				{Role: agent.RoleSystem, Content: "你是一位资深自媒体写手，擅长撰写吸引读者的文章。只输出文章内容，不要输出其他内容。"},
				{Role: agent.RoleUser, Content: prompt},
			}
			resp, err := provider.Chat(ctx, msgs, nil, &agent.LLMConfig{Temperature: 0.8, MaxTokens: 2048})
			if err != nil {
				return "", fmt.Errorf("生成文章失败: %w", err)
			}

			result, _ := json.Marshal(map[string]interface{}{
				"article": resp.Content,
				"prompt":  prompt,
				"message": "文章生成成功",
			})
			return string(result), nil
		},
		false,
	))
}
