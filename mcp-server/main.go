package main

import (
	"bufio"
	"log"
	"net/http"
	"os"
	"strings"
)

// loadEnv 从 .env 文件加载环境变量（不覆盖已存在的）
func loadEnv(filename string) {
	f, err := os.Open(filename)
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if os.Getenv(k) == "" {
			os.Setenv(k, v)
		}
	}
}

func main() {
	loadEnv(".env")
	port := os.Getenv("PORT")
	if port == "" {
		port = "9090"
	}

	mcpKey := os.Getenv("MCP_API_KEY")
	if mcpKey == "" {
		log.Fatal("请设置 MCP_API_KEY 环境变量（用于客户端鉴权）")
	}

	arkKey := os.Getenv("ARK_API_KEY")
	if arkKey == "" {
		log.Fatal("请设置 ARK_API_KEY 环境变量（用于调用火山引擎 API）")
	}

	arkBaseURL := os.Getenv("ARK_BASE_URL")
	if arkBaseURL == "" {
		arkBaseURL = "https://ark.cn-beijing.volces.com/api/v3"
	}

	imageModel := os.Getenv("ARK_IMAGE_MODEL")
	if imageModel == "" {
		imageModel = "doubao-seedream-5-0-260128"
	}

	videoModel := os.Getenv("ARK_VIDEO_MODEL")
	if videoModel == "" {
		videoModel = "doubao-seedance-1-5-pro-251215"
	}

	handler := NewMCPHandler(Config{
		MCPAPIKey:  mcpKey,
		ArkKey:     arkKey,
		ArkBaseURL: arkBaseURL,
		ImageModel: imageModel,
		VideoModel: videoModel,
	})

	mux := http.NewServeMux()
	mux.HandleFunc("POST /mcp", handler.HandleMCP)

	log.Printf("MCP Server 启动在 :%s", port)
	log.Printf("工具: generate_image, generate_video, query_video_task")
	log.Fatal(http.ListenAndServe(":"+port, mux))
}
