// Package ai 封装对大语言模型和 Embedding 模型的调用，业务代码只依赖这里定义的接口。
package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// Client 调用 OpenAI 兼容接口（/chat/completions、/embeddings）。
type Client struct {
	baseURL    string
	apiKey     string
	model      string
	embedModel string
	timeout    time.Duration
	httpClient *http.Client
	maxRetries int
}

func NewClient(baseURL, apiKey, model, embedModel string, timeout time.Duration) *Client {
	return &Client{
		baseURL:    strings.TrimRight(baseURL, "/"),
		apiKey:     apiKey,
		model:      model,
		embedModel: embedModel,
		timeout:    timeout,
		httpClient: &http.Client{Timeout: timeout},
		maxRetries: 2,
	}
}

// APIError 携带 HTTP 状态码，便于上层区分限流、参数错误等情况。
type APIError struct {
	Status int
	Body   string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("AI 接口返回 %d: %s", e.Status, e.Body)
}

func (e *APIError) retryable() bool {
	return e.Status == http.StatusTooManyRequests || e.Status >= http.StatusInternalServerError
}

type chatRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	Temperature float64       `json:"temperature"`
	MaxTokens   int           `json:"max_tokens,omitempty"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatResponse struct {
	Choices []struct {
		Message chatMessage `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// CompleteJSON 发送对话请求，并把模型返回的内容当作 JSON 解析到 out。
// 解析失败或接口限流时会有限次重试，不会无限重试。
func (c *Client) CompleteJSON(ctx context.Context, system, user string, out any) error {
	var lastErr error
	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		if attempt > 0 {
			// 指数退避：1s、2s
			if err := sleep(ctx, time.Duration(1<<(attempt-1))*time.Second); err != nil {
				return err
			}
		}
		content, err := c.completeOnce(ctx, system, user)
		if err != nil {
			if retryable(err) {
				lastErr = err
				continue
			}
			return err
		}
		if err := json.Unmarshal(extractJSON(content), out); err != nil {
			// 不记录模型输出内容，避免把用户文档内容写进日志。
			slog.Warn("ai json parse failed", "raw_len", len(content))
			lastErr = fmt.Errorf("模型返回的内容不是有效 JSON: %w", err)
			continue
		}
		return nil
	}
	return lastErr
}

// Complete 发送对话请求并返回模型生成的纯文本。限流或服务端错误时会有限次重试。
func (c *Client) Complete(ctx context.Context, system, user string) (string, error) {
	var lastErr error
	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		if attempt > 0 {
			if err := sleep(ctx, time.Duration(1<<(attempt-1))*time.Second); err != nil {
				return "", err
			}
		}
		content, err := c.completeOnce(ctx, system, user)
		if err != nil {
			if retryable(err) {
				lastErr = err
				continue
			}
			return "", err
		}
		return content, nil
	}
	return "", lastErr
}

func retryable(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.retryable()
}

func (c *Client) completeOnce(ctx context.Context, system, user string) (string, error) {
	body, err := json.Marshal(chatRequest{
		Model: c.model,
		Messages: []chatMessage{
			{Role: "system", Content: system},
			{Role: "user", Content: user},
		},
		Temperature: 0.2,
		MaxTokens:   2048,
	})
	if err != nil {
		return "", err
	}
	return c.post(ctx, "/chat/completions", body)
}

// extractJSON 去掉模型可能附带的 Markdown 代码块标记，只保留 JSON 本体。
func extractJSON(content string) []byte {
	s := strings.TrimSpace(content)
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	if i := strings.IndexByte(s, '{'); i > 0 {
		s = s[i:]
	}
	if j := strings.LastIndexByte(s, '}'); j >= 0 && j < len(s)-1 {
		s = s[:j+1]
	}
	return []byte(strings.TrimSpace(s))
}

func (c *Client) post(ctx context.Context, path string, payload []byte) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("请求 AI 接口失败: %w", err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		// 日志里不记录请求内容，避免泄露用户资料。
		return "", &APIError{Status: resp.StatusCode, Body: truncate(string(data), 300)}
	}

	var parsed chatResponse
	if err := json.Unmarshal(data, &parsed); err != nil {
		return "", fmt.Errorf("解析 AI 接口响应失败: %w", err)
	}
	if parsed.Error != nil {
		return "", fmt.Errorf("AI 接口返回错误: %s", parsed.Error.Message)
	}
	if len(parsed.Choices) == 0 || strings.TrimSpace(parsed.Choices[0].Message.Content) == "" {
		return "", errors.New("AI 接口没有返回内容")
	}
	return parsed.Choices[0].Message.Content, nil
}

func sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// LogCall 记录一次模型调用的耗时，不包含密钥和请求内容。
func LogCall(task string, start time.Time, err error) {
	if err != nil {
		slog.Warn("ai call failed", "task", task, "duration_ms", time.Since(start).Milliseconds(), "err", err)
		return
	}
	slog.Info("ai call ok", "task", task, "duration_ms", time.Since(start).Milliseconds())
}
