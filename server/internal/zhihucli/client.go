// Package zhihucli 封装知乎开放平台官方 CLI。
//
// 只用最小命令集：hot / search zhihu / search global / quota。
// 输出统一是 {Code,Message,Data}；本包把 Data.Items 归一化成 Item。
// 任何 Code!=0、非零退出、超时都映射为可判定的错误，不做静默降级。
package zhihucli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

var (
	ErrCLINotFound = errors.New("zhihu: cli binary not found")
	ErrCLIFailed   = errors.New("zhihu: cli failed")
	ErrCLIQuota    = errors.New("zhihu: quota or rate limited")
)

// Item 一条知乎内容（回答/文章/热榜条目）。
type Item struct {
	Title       string
	URL         string
	Author      string
	ContentText string
	Query       string
}

// Quota 一个额度项的剩余量。
type Quota struct {
	APIID     string
	Remaining int64
}

// Client 通过子进程调用官方 CLI。并发安全（每次调用起独立进程）。
type Client struct {
	Bin     string
	Secret  string
	Timeout time.Duration
}

func New(bin, secret string) *Client {
	if strings.TrimSpace(bin) == "" {
		bin = "zhihu-cli"
	}
	return &Client{Bin: bin, Secret: secret, Timeout: 60 * time.Second}
}

func (c *Client) Hot(ctx context.Context, limit int) ([]Item, error) {
	return c.items(ctx, "hot", "--limit", strconv.Itoa(limit))
}

func (c *Client) SearchZhihu(ctx context.Context, query string, count int) ([]Item, error) {
	return c.items(ctx, "search", "zhihu", "--query", query, "--count", strconv.Itoa(count))
}

func (c *Client) SearchGlobal(ctx context.Context, query string, count int) ([]Item, error) {
	return c.items(ctx, "search", "global", "--query", query, "--count", strconv.Itoa(count))
}

// QuestionAnswers 返回问题下的回答摘要。
func (c *Client) QuestionAnswers(ctx context.Context, questionURL string, limit int) ([]Item, error) {
	return c.items(ctx, "question", "answers", "--question-url", questionURL, "--limit", strconv.Itoa(limit))
}

// Quota 返回各 API 的剩余额度；只关心调用成功与否时可直接忽略 map。
func (c *Client) Quota(ctx context.Context) ([]Quota, error) {
	raw, err := c.run(ctx, "quota")
	if err != nil {
		return nil, err
	}
	var env envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("%w: parse quota: %v", ErrCLIFailed, err)
	}
	if env.Code != 0 {
		return nil, codeError(env.Code, env.Message)
	}
	var list []struct {
		APIID     string `json:"APIID"`
		APIId     string `json:"ApiId"`
		Remaining int64  `json:"RemainingQuota"`
	}
	if err := json.Unmarshal(env.Data, &list); err != nil {
		// 有些版本返回 {Items:[...]}，兼容一下。
		var wrap struct {
			Items []struct {
				APIID     string `json:"APIID"`
				Remaining int64  `json:"RemainingQuota"`
			} `json:"Items"`
		}
		if err2 := json.Unmarshal(env.Data, &wrap); err2 != nil {
			return nil, fmt.Errorf("%w: parse quota data: %v", ErrCLIFailed, err)
		}
		for _, q := range wrap.Items {
			list = append(list, struct {
				APIID     string `json:"APIID"`
				APIId     string `json:"ApiId"`
				Remaining int64  `json:"RemainingQuota"`
			}{APIID: q.APIID, Remaining: q.Remaining})
		}
	}
	out := make([]Quota, 0, len(list))
	for _, q := range list {
		id := q.APIID
		if id == "" {
			id = q.APIId
		}
		out = append(out, Quota{APIID: id, Remaining: q.Remaining})
	}
	return out, nil
}

func (c *Client) items(ctx context.Context, args ...string) ([]Item, error) {
	raw, err := c.run(ctx, args...)
	if err != nil {
		return nil, err
	}
	return parseItems(raw)
}

type envelope struct {
	Code    int             `json:"Code"`
	Message string          `json:"Message"`
	Data    json.RawMessage `json:"Data"`
}

type rawItem struct {
	Title       string `json:"Title"`
	URL         string `json:"Url"`
	URL2        string `json:"URL"`
	Author      string `json:"AuthorName"`
	ContentText string `json:"ContentText"`
	Summary     string `json:"Summary"`
	Excerpt     string `json:"Excerpt"`
}

func parseItems(raw []byte) ([]Item, error) {
	var env envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("%w: parse envelope: %v", ErrCLIFailed, err)
	}
	if env.Code != 0 {
		return nil, codeError(env.Code, env.Message)
	}
	var withItems struct {
		Items []rawItem `json:"Items"`
	}
	var raws []rawItem
	if err := json.Unmarshal(env.Data, &withItems); err == nil && withItems.Items != nil {
		raws = withItems.Items
	} else if err := json.Unmarshal(env.Data, &raws); err != nil {
		return nil, fmt.Errorf("%w: parse items: %v", ErrCLIFailed, err)
	}
	out := make([]Item, 0, len(raws))
	for _, r := range raws {
		url := r.URL
		if url == "" {
			url = r.URL2
		}
		if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
			continue
		}
		text := r.ContentText
		if text == "" {
			text = r.Summary
		}
		if text == "" {
			text = r.Excerpt
		}
		author := r.Author
		if author == "" {
			author = "知乎用户"
		}
		out = append(out, Item{Title: r.Title, URL: url, Author: author, ContentText: text})
	}
	return out, nil
}

func (c *Client) run(ctx context.Context, args ...string) ([]byte, error) {
	if _, err := exec.LookPath(c.Bin); err != nil {
		return nil, fmt.Errorf("%w: %s", ErrCLINotFound, c.Bin)
	}
	runCtx := ctx
	if c.Timeout > 0 {
		var cancel context.CancelFunc
		runCtx, cancel = context.WithTimeout(ctx, c.Timeout)
		defer cancel()
	}
	cmd := exec.CommandContext(runCtx, c.Bin, args...)
	cmd.Env = append(os.Environ(), "NO_COLOR=1")
	if c.Secret != "" {
		cmd.Env = append(cmd.Env, "ZHIHU_ACCESS_SECRET="+c.Secret)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if runCtx.Err() != nil {
			return nil, fmt.Errorf("%w: %v", ErrCLIFailed, runCtx.Err())
		}
		if msg != "" {
			return nil, fmt.Errorf("%w: %s", ErrCLIFailed, msg)
		}
		return nil, fmt.Errorf("%w: %v", ErrCLIFailed, err)
	}
	return out, nil
}

func codeError(code int, msg string) error {
	if code == 30001 || code == 30002 {
		return fmt.Errorf("%w: code=%d %s", ErrCLIQuota, code, msg)
	}
	return fmt.Errorf("%w: code=%d %s", ErrCLIFailed, code, msg)
}
