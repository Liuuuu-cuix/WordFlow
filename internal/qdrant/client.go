// Package qdrant 封装 Qdrant 的 REST 接口，只提供项目需要的最小能力。
// 不引入官方 SDK，直接使用 HTTP，方便测试和替换。
package qdrant

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Point 是待写入的一条向量记录。
type Point struct {
	ID      uint64         `json:"id"`
	Vector  []float32      `json:"vector"`
	Payload map[string]any `json:"payload"`
}

// Hit 是一条检索结果。
type Hit struct {
	Score   float32        `json:"score"`
	Payload map[string]any `json:"payload"`
}

// Client 通过 HTTP 访问 Qdrant。
type Client struct {
	baseURL    string
	apiKey     string
	collection string
	httpClient *http.Client
}

func New(host, port, apiKey, collection string) *Client {
	base := fmt.Sprintf("http://%s:%s", host, port)
	return &Client{
		baseURL:    base,
		apiKey:     apiKey,
		collection: collection,
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

// EnsureCollection 创建集合（已存在则忽略错误）。
func (c *Client) EnsureCollection(ctx context.Context, dimension int) error {
	body, _ := json.Marshal(map[string]any{
		"vectors": map[string]any{"size": dimension, "distance": "Cosine"},
	})
	req, err := c.newRequest(ctx, http.MethodPut, "/collections/"+c.collection, body)
	if err != nil {
		return err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("连接 Qdrant 失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return fmt.Errorf("创建集合失败，Qdrant 返回 %d: %s", resp.StatusCode, truncate(string(data), 300))
	}
	return nil
}

// Upsert 写入或覆盖一批向量点。
func (c *Client) Upsert(ctx context.Context, points []Point) error {
	if len(points) == 0 {
		return nil
	}
	body, _ := json.Marshal(map[string]any{"points": points})
	req, err := c.newRequest(ctx, http.MethodPut, "/collections/"+c.collection+"/points?wait=true", body)
	if err != nil {
		return err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("写入向量失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return fmt.Errorf("写入向量失败，Qdrant 返回 %d: %s", resp.StatusCode, truncate(string(data), 300))
	}
	return nil
}

type searchResponse struct {
	Result []Hit `json:"result"`
}

// Search 按向量检索，filter 决定检索范围（必须带上用户过滤条件）。
func (c *Client) Search(ctx context.Context, vector []float32, filter map[string]any, limit int) ([]Hit, error) {
	body, _ := json.Marshal(map[string]any{
		"vector":       vector,
		"limit":        limit,
		"filter":       filter,
		"with_payload": true,
	})
	req, err := c.newRequest(ctx, http.MethodPost, "/collections/"+c.collection+"/points/search", body)
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("检索向量失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return nil, fmt.Errorf("检索向量失败，Qdrant 返回 %d: %s", resp.StatusCode, truncate(string(data), 300))
	}
	var out searchResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&out); err != nil {
		return nil, fmt.Errorf("解析检索结果失败: %w", err)
	}
	return out.Result, nil
}

// Delete 按过滤条件删除向量点。
func (c *Client) Delete(ctx context.Context, filter map[string]any) error {
	body, _ := json.Marshal(map[string]any{"filter": filter})
	req, err := c.newRequest(ctx, http.MethodPost, "/collections/"+c.collection+"/points/delete?wait=true", body)
	if err != nil {
		return err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("删除向量失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return fmt.Errorf("删除向量失败，Qdrant 返回 %d: %s", resp.StatusCode, truncate(string(data), 300))
	}
	return nil
}

func (c *Client) newRequest(ctx context.Context, method, path string, body []byte) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.apiKey != "" {
		req.Header.Set("api-key", c.apiKey)
	}
	return req, nil
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
