// Package llm 可选的大模型解释增强：调用本地 Ollama 对着法做自然语言点评。
// 不配置或调用失败时，上层回退到内置的规则版解释，不影响主流程。
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// Ollama 本地 Ollama 服务客户端。
type Ollama struct {
	BaseURL string // 如 http://localhost:11434
	Model   string // 如 qwen2.5:7b
	client  *http.Client
}

// NewOllama 创建客户端。
func NewOllama(baseURL, model string) *Ollama {
	return &Ollama{
		BaseURL: baseURL,
		Model:   model,
		client:  &http.Client{Timeout: 90 * time.Second},
	}
}

// Available 探测 Ollama 服务是否可达。
func (o *Ollama) Available(ctx context.Context) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, o.BaseURL+"/api/tags", nil)
	if err != nil {
		return false
	}
	resp, err := o.client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

type generateReq struct {
	Model  string `json:"model"`
	Prompt string `json:"prompt"`
	System string `json:"system"`
	Stream bool   `json:"stream"`
}

type generateResp struct {
	Response string `json:"response"`
}

const systemPrompt = "你是一位中国象棋教练。根据给出的局面信息和引擎分析，用通俗中文点评这步棋，" +
	"3 句话以内：先说这步棋好坏及原因，再给改进建议。不要复述 FEN，不要使用 Markdown。"

// ExplainMove 请求大模型点评一步棋。prompt 由调用方拼好上下文。
func (o *Ollama) ExplainMove(ctx context.Context, prompt string) (string, error) {
	body, err := json.Marshal(generateReq{
		Model:  o.Model,
		Prompt: prompt,
		System: systemPrompt,
		Stream: false,
	})
	if err != nil {
		return "", fmt.Errorf("marshal request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		o.BaseURL+"/api/generate", bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("new request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := o.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("ollama request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("ollama status %d（模型 %s 是否已 pull？）", resp.StatusCode, o.Model)
	}
	var out generateResp
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", fmt.Errorf("decode response: %w", err)
	}
	return out.Response, nil
}
