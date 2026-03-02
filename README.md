# AI 智能体与 MCP 示例

一个用 Go 从零实现的 AI Agent 和 MCP 协议示例，帮助你理解 Agent + MCP 的核心原理。

零依赖、单二进制、代码量极小——适合作为学习 AI Agent 和 MCP 协议的起点。

## 项目概述

这是一个完整的 AI 智能体系统，展示了如何构建支持多轮对话、工具调用和 MCP 协议扩展的 AI Agent。项目采用 Go 语言实现后端核心，包含 Agent 编排引擎、MCP 客户端（支持 stdio/HTTP 双模式）、工具注册管理等模块，前端使用原生 HTML/CSS/JS 实现现代化界面。

**技术栈**：Go, JavaScript, HTML/CSS, MCP 协议, OpenAI 兼容 API

**核心特性**：
- ✅ 完整的 AI Agent 编排循环（LLM → Tool → LLM）
- ✅ MCP 协议完整实现（stdio + HTTP 双模式）
- ✅ 动态工具扩展系统
- ✅ 实时流式响应（SSE）
- ✅ 零依赖、单二进制部署
- ✅ 现代化前端界面

## 它能做什么

- **多轮对话** — 基于任意 OpenAI 兼容 LLM（豆包、DeepSeek、GPT、Kimi……）
- **Function Calling** — Agent 自动编排工具调用循环
- **MCP 工具扩展** — 通过 MCP 协议动态加载外部工具，支持 stdio 和 HTTP 两种传输方式
- **内置文章写作** — 演示如何用 Tool 扩展 Agent 能力

## 快速开始

### 环境要求

- Go 1.22+
- 一个支持 Function Calling 的 LLM API（如豆包、DeepSeek、OpenAI）

### 启动

```bash
git clone https://github.com/dotaclover/ai-mcp-demo.git
cd ai-mcp-demo
go run main.go
```

打开 `http://localhost:58712`，在侧边栏填入你的 LLM 配置：

| 配置项 | 说明 | 示例 |
|--------|------|------|
| LLM Base URL | OpenAI 兼容接口地址 | `https://ark.cn-beijing.volces.com/api/v3` |
| LLM Model | 模型名称（需支持 function calling） | `doubao-seed-2-0-pro-260215` |
| LLM API Key | 你的 API Key | `sk-...` |

点击保存，开始对话。此时 Agent 已经可以工作了，内置了 `write_article` 工具。

---

## 一步一步开启 MCP

项目自带 3 个 MCP Server 配置，默认全部关闭。下面逐个开启。

### MCP 配置文件

所有 MCP Server 在 `mcp.json` 中配置：

```json
{
  "mcpServers": {
    "server-name": {
      "command": "...",        // stdio 模式：启动命令
      "args": ["..."],         // stdio 模式：命令参数
      "url": "...",            // HTTP 模式：远程地址
      "apiKey": "...",         // HTTP 模式：鉴权 Key
      "description": "...",   // 描述（仅注释用）
      "disabled": true         // true=跳过，false=启用
    }
  }
}
```

启动时程序会读取此文件，连接所有 `disabled: false` 的 Server，获取它们提供的工具并注册到 Agent。

### 第一步：开启网页抓取（fetch）

这是一个 stdio 模式的 MCP Server，通过启动子进程通信。

**1. 安装 uv（Python 包管理器）**

```bash
# macOS / Linux
curl -LsSf https://astral.sh/uv/install.sh | sh

# Windows PowerShell
powershell -ExecutionPolicy ByPass -c "irm https://astral.sh/uv/install.ps1 | iex"
```

**2. 修改 `mcp.json`，把 fetch 的 `disabled` 改为 `false`**

```json
"fetch": {
  "command": "uvx",
  "args": ["mcp-server-fetch"],
  "description": "网页抓取工具，获取任意 URL 内容并转为 Markdown",
  "disabled": false
}
```

**3. 重启服务**

```bash
go run main.go
```

看到以下日志说明连接成功：

```
[MCP] 正在启动本地服务器 fetch...
[MCP] fetch 初始化成功: server=mcp-server-fetch/...
[MCP] MCP 已启用
```

**4. 试一试**

> 帮我总结一下 https://go.dev 这个网页的内容

### 第二步：开启搜索（ddg-search）

同样是 stdio 模式，使用 DuckDuckGo 搜索，免费无需 API Key。

**1. 修改 `mcp.json`，把 ddg-search 的 `disabled` 改为 `false`**

```json
"ddg-search": {
  "command": "uvx",
  "args": ["duckduckgo-mcp-server"],
  "description": "DuckDuckGo 搜索，免费无需 API Key",
  "disabled": false
}
```

**2. 重启服务，试一试**

> 搜索一下最近的 AI 新闻

### 第三步：开启 AI 图片/视频生成（ai-media）

这是一个 **HTTP 模式**的 MCP Server——一个独立运行的 Go 服务，通过 HTTP JSON-RPC 通信。它的代码在 `mcp-server/` 目录。

**1. 配置 MCP Server**

```bash
cd mcp-server
cp .env.example .env
```

编辑 `.env`，填入你的火山引擎 API Key：

```env
MCP_API_KEY=your-mcp-api-key        # 自定义一个 Key，用于客户端鉴权
ARK_API_KEY=your-ark-api-key        # 火山引擎 API Key
ARK_BASE_URL=https://ark.cn-beijing.volces.com/api/v3
ARK_IMAGE_MODEL=doubao-seedream-5-0-260128
ARK_VIDEO_MODEL=doubao-seedance-1-5-pro-251215
PORT=9090
```

**2. 启动 MCP Server**

```bash
cd mcp-server
go run .
```

看到 `MCP Server 启动在 :9090` 即可。

**3. 修改 `mcp.json`，把 ai-media 的 `disabled` 改为 `false`，并设置你的 `apiKey`**

```json
"ai-media": {
  "url": "http://localhost:9090/mcp",
  "apiKey": "your-mcp-api-key",
  "description": "AI 图片/视频生成（远程 MCP Server）",
  "disabled": false
}
```

> `apiKey` 要和 MCP Server `.env` 里的 `MCP_API_KEY` 一致。

**4. 重启主服务，试一试**

> 帮我生成一张日落海滩的图片

---

## 自己实现一个 MCP Server

MCP（Model Context Protocol）的本质很简单：**JSON-RPC 2.0**。

Client 和 Server 之间只需要 3 次交互就能完成工具调用：

```
Client                          Server
  |                                |
  |--- initialize --------------->|   握手
  |<-- result --------------------|
  |--- notifications/initialized->|   通知就绪
  |                                |
  |--- tools/list ---------------->|   获取工具列表
  |<-- result: [{name, schema}] --|
  |                                |
  |--- tools/call {name, args} --->|   调用工具
  |<-- result: [{type, text}] ----|
```

### 最小实现

下面用 Go 写一个最小的 MCP Server（HTTP 模式），只提供一个 `hello` 工具：

```go
package main

import (
    "encoding/json"
    "fmt"
    "net/http"
)

// JSON-RPC 2.0
type Request struct {
    JSONRPC string          `json:"jsonrpc"`
    ID      any             `json:"id,omitempty"`
    Method  string          `json:"method"`
    Params  json.RawMessage `json:"params,omitempty"`
}

type Response struct {
    JSONRPC string      `json:"jsonrpc"`
    ID      any         `json:"id,omitempty"`
    Result  interface{} `json:"result,omitempty"`
}

func main() {
    http.HandleFunc("POST /mcp", func(w http.ResponseWriter, r *http.Request) {
        var req Request
        json.NewDecoder(r.Body).Decode(&req)

        var result interface{}
        switch req.Method {

        case "initialize":
            result = map[string]interface{}{
                "protocolVersion": "2024-11-05",
                "serverInfo":      map[string]string{"name": "my-mcp", "version": "1.0"},
                "capabilities":    map[string]interface{}{"tools": map[string]bool{"listChanged": false}},
            }

        case "notifications/initialized":
            w.WriteHeader(http.StatusNoContent)
            return

        case "tools/list":
            result = map[string]interface{}{
                "tools": []map[string]interface{}{
                    {
                        "name":        "hello",
                        "description": "Say hello to someone",
                        "inputSchema": map[string]interface{}{
                            "type": "object",
                            "properties": map[string]interface{}{
                                "name": map[string]string{
                                    "type":        "string",
                                    "description": "The person's name",
                                },
                            },
                            "required": []string{"name"},
                        },
                    },
                },
            }

        case "tools/call":
            var params struct {
                Name      string         `json:"name"`
                Arguments map[string]any `json:"arguments"`
            }
            json.Unmarshal(req.Params, &params)

            name, _ := params.Arguments["name"].(string)
            result = map[string]interface{}{
                "content": []map[string]string{
                    {"type": "text", "text": fmt.Sprintf("Hello, %s!", name)},
                },
            }
        }

        w.Header().Set("Content-Type", "application/json")
        json.NewEncoder(w).Encode(Response{JSONRPC: "2.0", ID: req.ID, Result: result})
    })

    fmt.Println("MCP Server on :9091")
    http.ListenAndServe(":9091", nil)
}
```

把它添加到 `mcp.json`：

```json
"my-tool": {
  "url": "http://localhost:9091/mcp",
  "description": "My custom MCP tool",
  "disabled": false
}
```

重启主服务，Agent 就能使用你的 `hello` 工具了。

### 两种传输方式

| 方式 | 适用场景 | 配置字段 | 通信机制 |
|------|---------|---------|---------|
| **stdio** | 本地命令行工具 | `command` + `args` | 主进程启动子进程，通过 stdin/stdout 交换 JSON-RPC |
| **HTTP** | 远程服务、微服务 | `url` + `apiKey` | 标准 HTTP POST，每次请求一个 JSON-RPC call |

两种方式的 JSON-RPC 消息格式完全一致，只是传输通道不同。

### MCP 协议要点

1. **握手**：Client 发送 `initialize`，Server 返回协议版本和能力声明；Client 再发 `notifications/initialized` 通知
2. **工具发现**：`tools/list` 返回工具列表，每个工具包含 `name`、`description` 和 JSON Schema 格式的 `inputSchema`
3. **工具调用**：`tools/call` 传入工具名和参数，返回 `content` 数组（支持 text、image 等类型）
4. **工具命名**：Agent 注册时会自动加上 Server 名前缀（如 `fetch_fetch`、`ai-media_generate_image`），避免命名冲突

---

## 项目结构

```
.
├── main.go                    # 入口：启动 HTTP 服务，嵌入前端静态文件
├── mcp.json                   # MCP Server 配置（stdio / HTTP）
├── agent/                     # AI Agent 核心（零外部依赖）
│   ├── agent.go               # Agent 编排循环（LLM → Tool → LLM → ...）
│   ├── config.go              # Agent 配置 & System Prompt
│   ├── llm.go                 # LLM Provider 接口定义
│   ├── llm_openai.go          # OpenAI 兼容 API 实现
│   ├── tool.go                # 工具定义 & 注册表
│   ├── mcp_client.go          # MCP 客户端（stdio + HTTP 双传输，零依赖）
│   ├── mcp_manager.go         # MCP 多 Server 管理器
│   ├── message.go             # 消息 & ToolCall 结构
│   └── errors.go              # 错误类型
├── api/                       # HTTP API 层
│   ├── handler.go             # /api/chat（SSE 流式）、/api/reset、MCP 加载
│   └── tools.go               # 内置工具（write_article 文章写作）
├── mcp-server/                # 示例 MCP Server（HTTP 模式，AI 图片/视频生成）
│   ├── main.go                # 入口 & 配置
│   ├── handler.go             # MCP JSON-RPC 处理 & 工具注册
│   ├── doubao.go              # 火山引擎 API 调用
│   └── .env.example           # 环境变量示例
└── web/                       # 前端（原生 HTML/CSS/JS，go:embed 嵌入）
    ├── index.html
    ├── favicon.svg
    ├── css/style.css
    └── js/app.js
```

## Agent 工作原理

```
用户输入
   ↓
┌──────────────────────────────┐
│  Agent 编排循环（最多 10 轮） │
│                              │
│  1. 发送消息 → LLM           │
│  2. LLM 返回 tool_calls?    │
│     ├─ 否 → 返回最终回复      │
│     └─ 是 → 执行工具          │
│            ├─ 内置工具        │
│            └─ MCP 工具        │
│  3. 工具结果追加到消息        │
│  4. 回到第 1 步              │
└──────────────────────────────┘
   ↓
流式返回（SSE）→ 前端实时展示
```

## 部署

Go 编译后是单一二进制文件，前端通过 `go:embed` 打包在内：

```bash
go build -o ai-mcp-demo
PORT=58712 ./ai-mcp-demo
```

## 二次开发建议

### 1. 扩展内置工具
- 在 `api/tools.go` 中添加新的工具函数
- 实现 `Tool` 接口：`Name()`, `Description()`, `InputSchema()`, `Execute()`
- 在 `api/handler.go` 的 `initTools()` 中注册新工具

### 2. 集成更多 MCP Server
- 查找社区 MCP Server：https://github.com/modelcontextprotocol/servers
- 在 `mcp.json` 中添加配置，支持 stdio 或 HTTP 模式
- 常用 Server：文件系统操作、数据库查询、API 调用等

### 3. 增强 Agent 能力
- 修改 `agent/config.go` 中的 System Prompt 优化 Agent 行为
- 在 `agent/agent.go` 中调整工具调用循环逻辑
- 添加工具调用结果的后处理逻辑

### 4. 前端功能扩展
- 在 `web/js/app.js` 中添加新的 UI 功能
- 扩展 `web/css/style.css` 美化界面
- 添加工具调用可视化、对话历史管理等

### 5. 生产环境优化
- 添加 Prometheus 监控指标
- 实现工具调用限流和熔断
- 添加对话持久化到数据库
- 实现多租户支持

### 6. 学习路径建议
1. 先运行现有项目，理解 Agent 工作流程
2. 阅读 `agent/mcp_client.go` 学习 MCP 协议实现
3. 参考 `mcp-server/` 实现自定义 MCP Server
4. 扩展工具系统，添加业务相关功能

## 许可证

MIT License
