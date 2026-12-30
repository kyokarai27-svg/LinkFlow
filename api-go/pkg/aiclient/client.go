package aiclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Client OpenAI 兼容的 Chat Completions 客户端
// 支持: OpenAI, DeepSeek, Kimi, 通义千问, 智谱 GLM, Ollama, 以及任何实现 /v1/chat/completions 的服务
type Client struct {
	baseURL     string
	apiKey      string
	model       string
	temperature float64
	maxTokens   int
	httpClient  *http.Client
}

// Config 构造参数
type Config struct {
	BaseURL     string
	APIKey      string
	Model       string
	Temperature float64
	MaxTokens   int
	Timeout     time.Duration
}

func New(cfg Config) *Client {
	if cfg.Timeout <= 0 {
		cfg.Timeout = 30 * time.Second
	}
	if cfg.MaxTokens <= 0 {
		cfg.MaxTokens = 2000
	}
	return &Client{
		baseURL:     strings.TrimRight(cfg.BaseURL, "/"),
		apiKey:      cfg.APIKey,
		model:       cfg.Model,
		temperature: cfg.Temperature,
		maxTokens:   cfg.MaxTokens,
		httpClient:  &http.Client{Timeout: cfg.Timeout},
	}
}

// Message OpenAI chat message
type Message struct {
	Role    string `json:"role"`    // system | user | assistant
	Content string `json:"content"`
}

type chatRequest struct {
	Model       string    `json:"model"`
	Messages    []Message `json:"messages"`
	Temperature float64   `json:"temperature"`
	MaxTokens   int       `json:"max_tokens,omitempty"`
	Stream      bool      `json:"stream"`
	ResponseFormat *respFormat `json:"response_format,omitempty"`
}

type respFormat struct {
	Type string `json:"type"` // "json_object"
}

type chatResponse struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Model   string `json:"model"`
	Choices []struct {
		Index   int     `json:"index"`
		Message Message `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
	Error *apiError `json:"error,omitempty"`
}

type apiError struct {
	Message string `json:"message"`
	Type    string `json:"type"`
	Code    string `json:"code"`
}

// ChatOptions 单次请求选项覆盖
type ChatOptions struct {
	Temperature *float64
	MaxTokens   *int
	JSONMode    bool // 要求返回严格 JSON 对象
}

// Chat 发送 chat completion 请求,返回助手回复字符串
func (c *Client) Chat(ctx context.Context, messages []Message, opts *ChatOptions) (string, error) {
	if c.baseURL == "" {
		return "", errors.New("aiclient: base_url not configured")
	}
	if c.model == "" {
		return "", errors.New("aiclient: model not configured")
	}

	req := chatRequest{
		Model:       c.model,
		Messages:    messages,
		Temperature: c.temperature,
		MaxTokens:   c.maxTokens,
		Stream:      false,
	}
	if opts != nil {
		if opts.Temperature != nil {
			req.Temperature = *opts.Temperature
		}
		if opts.MaxTokens != nil {
			req.MaxTokens = *opts.MaxTokens
		}
		if opts.JSONMode {
			req.ResponseFormat = &respFormat{Type: "json_object"}
		}
	}

	body, err := json.Marshal(req)
	if err != nil {
		return "", err
	}

	url := c.baseURL + "/chat/completions"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	if c.apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
	}

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return "", fmt.Errorf("aiclient: request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))

	if resp.StatusCode >= 400 {
		var errResp chatResponse
		_ = json.Unmarshal(respBody, &errResp)
		if errResp.Error != nil && errResp.Error.Message != "" {
			return "", fmt.Errorf("aiclient: %s (http %d)", errResp.Error.Message, resp.StatusCode)
		}
		snippet := string(respBody)
		if len(snippet) > 200 {
			snippet = snippet[:200] + "..."
		}
		return "", fmt.Errorf("aiclient: http %d: %s", resp.StatusCode, snippet)
	}

	var parsed chatResponse
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return "", fmt.Errorf("aiclient: decode: %w", err)
	}
	if parsed.Error != nil {
		return "", fmt.Errorf("aiclient: %s", parsed.Error.Message)
	}
	if len(parsed.Choices) == 0 {
		return "", errors.New("aiclient: empty choices")
	}
	return parsed.Choices[0].Message.Content, nil
}

// Model 返回当前配置的模型 ID
func (c *Client) Model() string { return c.model }

// Ping 发一个极简 prompt 验证连通性与鉴权
func (c *Client) Ping(ctx context.Context) error {
	_, err := c.Chat(ctx, []Message{
		{Role: "user", Content: "ping"},
	}, &ChatOptions{MaxTokens: intPtr(10)})
	return err
}

func intPtr(i int) *int { return &i }

// === 包级单例:允许 controller 直接使用 aiclient.Default() ===

var (
	defaultClient *Client
	defaultMu     sync.RWMutex
)

// SetDefault 替换全局 AI 客户端(保存 AI 配置后调用)
func SetDefault(c *Client) {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	defaultClient = c
}

// Default 返回当前全局 AI 客户端(nil 表示未配置)
func Default() *Client {
	defaultMu.RLock()
	defer defaultMu.RUnlock()
	return defaultClient
}
