// Package llm 是一个最小 OpenAI 兼容 Chat Completions 客户端。
//
// 只做内容生产需要的一件事：给定 system/user 提示词，取回 JSON 文本并反序列化。
// 不引第三方 SDK，避免把模型供应商绑死在依赖里。
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

var (
	ErrNotConfigured = errors.New("llm: api key or base url not configured")
	ErrUpstream      = errors.New("llm: upstream error")
	ErrInvalidJSON   = errors.New("llm: response is not valid json")
)

type Client struct {
	BaseURL string
	APIKey  string
	Model   string
	HTTP    *http.Client
}

type Usage struct {
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
}

func New(baseURL, apiKey, model string) *Client {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = "https://api.openai.com/v1"
	}
	return &Client{
		BaseURL: strings.TrimRight(baseURL, "/"),
		APIKey:  apiKey,
		Model:   model,
		HTTP:    &http.Client{Timeout: 120 * time.Second},
	}
}

func (c *Client) Ready() bool { return c.APIKey != "" && c.Model != "" }

// CompleteJSON 调用 chat/completions，把 choices[0].message.content 解码进 out。
// 兼容 ```json 围栏与前后多余文本：只截取第一个 '{' 到最后一个 '}'。
func (c *Client) CompleteJSON(ctx context.Context, system, user string, out any) (Usage, error) {
	if !c.Ready() {
		return Usage{}, ErrNotConfigured
	}
	body := map[string]any{
		"model":       c.Model,
		"temperature": 0.4,
		"messages": []map[string]string{
			{"role": "system", "content": system},
			{"role": "user", "content": user},
		},
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return Usage{}, err
	}

	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return Usage{}, ctx.Err()
			case <-time.After(time.Duration(attempt) * time.Second):
			}
		}
		content, usage, err := c.once(ctx, raw)
		if err == nil {
			if jerr := decodeJSON(content, out); jerr != nil {
				lastErr = jerr
				continue
			}
			return usage, nil
		}
		lastErr = err
		var ue *upstreamError
		if errors.As(err, &ue) && ue.retryable {
			continue
		}
		return Usage{}, err
	}
	return Usage{}, lastErr
}

type upstreamError struct {
	status    int
	body      string
	retryable bool
}

func (e *upstreamError) Error() string {
	return fmt.Sprintf("%v: status=%d %s", ErrUpstream, e.status, e.body)
}

func (c *Client) once(ctx context.Context, payload []byte) (string, Usage, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return "", Usage{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.APIKey)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", Usage{}, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode/100 != 2 {
		return "", Usage{}, &upstreamError{
			status:    resp.StatusCode,
			body:      truncate(string(raw), 400),
			retryable: resp.StatusCode == 429 || resp.StatusCode >= 500,
		}
	}
	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
			TotalTokens      int `json:"total_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", Usage{}, fmt.Errorf("%w: %v", ErrUpstream, err)
	}
	if len(parsed.Choices) == 0 {
		return "", Usage{}, fmt.Errorf("%w: empty choices", ErrUpstream)
	}
	return parsed.Choices[0].Message.Content, Usage{
		PromptTokens:     parsed.Usage.PromptTokens,
		CompletionTokens: parsed.Usage.CompletionTokens,
		TotalTokens:      parsed.Usage.TotalTokens,
	}, nil
}

func decodeJSON(content string, out any) error {
	s := strings.TrimSpace(content)
	if i := strings.Index(s, "{"); i >= 0 {
		if j := strings.LastIndex(s, "}"); j > i {
			s = s[i : j+1]
		}
	}
	if err := json.Unmarshal([]byte(s), out); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidJSON, err)
	}
	return nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
