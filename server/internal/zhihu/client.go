package zhihu

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// 客户端可识别的错误。上层据此映射 HTTP 状态与业务码，不解析字符串。
var (
	// ErrAuthMissing 服务端没有配置 Access Secret，无法代表用户读取关注/创作。
	ErrAuthMissing = errors.New("zhihu: access secret not configured")
	// ErrTokenInvalid OAuth token 失效/过期，或开放平台鉴权失败（20001 / 401）。
	ErrTokenInvalid = errors.New("zhihu: token invalid or expired")
	// ErrRateLimited 频率或配额限制（30001 / 30002）。
	ErrRateLimited = errors.New("zhihu: rate limited")
	// ErrUpstream 上游其他错误（5xx、协议不符、解析失败）。
	ErrUpstream = errors.New("zhihu: upstream error")
)

// Token 是 /access_token 的成功响应。
type Token struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int64  `json:"expires_in"`
}

// Profile 是 /user 返回的授权用户信息。
// UID 用字符串保存：知乎数字 ID 会超过 JavaScript 安全整数范围，前端也不能先转 Number。
type Profile struct {
	UID         string
	HashID      string
	Fullname    string
	Gender      string
	Headline    string
	Description string
	AvatarURL   string
	URL         string
	Email       string
	PhoneNo     string
}

// Followee 是一条「关注的人」。
type Followee struct {
	Fullname      string `json:"Fullname"`
	URLToken      string `json:"UrlToken"`
	URL           string `json:"Url"`
	AvatarURL     string `json:"AvatarUrl"`
	Headline      string `json:"Headline"`
	Gender        int16  `json:"Gender"`
	FollowerCount int64  `json:"FollowerCount"`
}

// Content 是一条创作内容。
type Content struct {
	ContentType   string `json:"ContentType"`
	URL           string `json:"Url"`
	CreatedAt     int64  `json:"CreatedAt"`
	LikeCount     int64  `json:"LikeCount"`
	CommentCount  int64  `json:"CommentCount"`
	FavoriteCount int64  `json:"FavoriteCount"`
	Title         string `json:"Title"`
	Summary       string `json:"Summary"`
}

// Paging 是列表分页信息。NextOffset 是字符串，调用方原样回传，不要自己算。
type Paging struct {
	IsEnd      bool   `json:"IsEnd"`
	NextOffset string `json:"NextOffset"`
	Totals     int64  `json:"Totals"`
}

// List 是列表接口的统一返回。
type List[T any] struct {
	Items  []T
	Paging Paging
}

// Client 是知乎开放平台客户端。并发安全。
type Client struct {
	cfg Config
	hc  *http.Client
	now func() time.Time
}

// New 构造客户端。端点未填时补默认值，避免零值 Config 直接 panic 或请求空地址。
func New(cfg Config) *Client {
	if cfg.Endpoints.Authorize == "" {
		cfg.Endpoints = DefaultEndpoints()
	}
	return &Client{
		cfg: cfg,
		hc:  &http.Client{Timeout: 10 * time.Second},
		now: time.Now,
	}
}

// Config 返回当前配置副本。
func (c *Client) Config() Config { return c.cfg }

// WithHTTPClient 替换底层 HTTP 客户端（测试或代理场景）。
func (c *Client) WithHTTPClient(hc *http.Client) *Client {
	c.hc = hc
	return c
}

// AuthorizeURL 拼接知乎授权页地址。
// state 由调用方生成并留存在应用侧 Cookie 中；知乎当前实测不回传 state，
// 因此这里仍带上，但回调侧只做「有则校验、无则放行」。
func (c *Client) AuthorizeURL(redirectURI, state string) string {
	q := url.Values{}
	q.Set("redirect_uri", redirectURI)
	q.Set("app_id", c.cfg.AppID)
	q.Set("response_type", "code")
	if state != "" {
		q.Set("state", state)
	}
	return c.cfg.Endpoints.Authorize + "?" + q.Encode()
}

// Exchange 用授权码换取 access token。
func (c *Client) Exchange(ctx context.Context, code, redirectURI string) (*Token, error) {
	form := url.Values{}
	form.Set("app_id", c.cfg.AppID)
	form.Set("app_key", c.cfg.AppKey)
	form.Set("grant_type", "authorization_code")
	form.Set("redirect_uri", redirectURI)
	form.Set("code", code)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.Endpoints.Token,
		strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("%w: build token request: %v", ErrUpstream, err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	body, status, err := c.do(req)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, wrapStatus(status, body)
	}
	var tok Token
	if err := json.Unmarshal(body, &tok); err != nil {
		return nil, fmt.Errorf("%w: decode token: %v", ErrUpstream, err)
	}
	if tok.AccessToken == "" {
		return nil, fmt.Errorf("%w: empty access_token", ErrTokenInvalid)
	}
	return &tok, nil
}

// User 获取授权用户的基础信息。
//
// 线上响应有两种形态，都要兼容：
//   - 直接返回用户对象（uid/fullname/...）
//   - 包一层 {code:20000, data:{...}}；20000 是成功，不能当错误
func (c *Client) User(ctx context.Context, accessToken string) (*Profile, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.cfg.Endpoints.User, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: build user request: %v", ErrUpstream, err)
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")

	body, status, err := c.do(req)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, wrapStatus(status, body)
	}

	var env struct {
		Code int             `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	_ = json.Unmarshal(body, &env)

	raw := body
	if len(env.Data) > 0 && string(env.Data) != "null" {
		raw = env.Data
	}
	p, err := decodeProfile(raw)
	if err != nil {
		return nil, err
	}
	if p.UID == "" {
		return nil, fmt.Errorf("%w: user payload has no uid", ErrUpstream)
	}
	return p, nil
}

func decodeProfile(raw []byte) (*Profile, error) {
	var u struct {
		UID         json.Number `json:"uid"`
		HashID      string      `json:"hash_id"`
		Fullname    string      `json:"fullname"`
		Gender      string      `json:"gender"`
		Headline    string      `json:"headline"`
		Description string      `json:"description"`
		AvatarPath  string      `json:"avatar_path"`
		URL         string      `json:"url"`
		Email       string      `json:"email"`
		PhoneNo     string      `json:"phone_no"`
	}
	if err := json.Unmarshal(raw, &u); err != nil {
		return nil, fmt.Errorf("%w: decode user: %v", ErrUpstream, err)
	}
	p := &Profile{
		UID: u.UID.String(), HashID: u.HashID, Fullname: u.Fullname,
		Gender: u.Gender, Headline: u.Headline, Description: u.Description,
		AvatarURL: u.AvatarPath, URL: u.URL, Email: u.Email, PhoneNo: u.PhoneNo,
	}
	return p, nil
}

// Followees 读取授权用户的关注列表。offset 建议用上一页 NextOffset 原样传入。
func (c *Client) Followees(ctx context.Context, oauthToken string, offset, limit int64) (List[Followee], error) {
	return listOf[Followee](c, ctx, "/api/v1/user/followees", oauthToken, url.Values{}, offset, limit)
}

// Contents 读取授权用户的创作列表。contentType 取 all/answer/article/zvideo/pin/question。
func (c *Client) Contents(ctx context.Context, oauthToken, contentType string, offset, limit int64) (List[Content], error) {
	if contentType == "" {
		contentType = "all"
	}
	q := url.Values{}
	q.Set("ContentType", contentType)
	q.Set("SortField", "ts")
	q.Set("SortOrder", "desc")
	return listOf[Content](c, ctx, "/api/v1/user/contents", oauthToken, q, offset, limit)
}

// listOf 是列表接口的泛型实现。Go 不允许方法带类型参数，因此写成自由函数。
func listOf[T any](c *Client, ctx context.Context, path, oauthToken string, q url.Values, offset, limit int64) (List[T], error) {
	var out List[T]
	if c.cfg.AccessSecret == "" {
		return out, ErrAuthMissing
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	q.Set("Offset", strconv.FormatInt(offset, 10))
	q.Set("Limit", strconv.FormatInt(limit, 10))

	endpoint := c.cfg.Endpoints.Gateway + path + "?" + q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return out, fmt.Errorf("%w: build list request: %v", ErrUpstream, err)
	}
	req.Header.Set("Authorization", "Bearer "+c.cfg.AccessSecret)
	req.Header.Set("X-OAuth-Token", oauthToken)
	// 服务端要求秒级时间戳，不传直接拒绝。
	req.Header.Set("X-Request-Timestamp", strconv.FormatInt(c.now().Unix(), 10))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	body, status, err := c.do(req)
	if err != nil {
		return out, err
	}
	if status < 200 || status >= 300 {
		return out, wrapStatus(status, body)
	}

	var env struct {
		Code    *int   `json:"Code"`
		Message string `json:"Message"`
		Data    struct {
			Items  []T    `json:"Items"`
			Paging Paging `json:"Paging"`
		} `json:"Data"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return out, fmt.Errorf("%w: decode list: %v", ErrUpstream, err)
	}
	if env.Code != nil {
		switch *env.Code {
		case 0:
			// 成功
		case 20001:
			return out, ErrTokenInvalid
		case 30001, 30002:
			return out, ErrRateLimited
		default:
			return out, fmt.Errorf("%w: code=%d message=%s", ErrUpstream, *env.Code, env.Message)
		}
	}
	out.Items = env.Data.Items
	out.Paging = env.Data.Paging
	return out, nil
}

func (c *Client) do(req *http.Request) ([]byte, int, error) {
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("%w: %v", ErrUpstream, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, resp.StatusCode, fmt.Errorf("%w: read body: %v", ErrUpstream, err)
	}
	return body, resp.StatusCode, nil
}

func wrapStatus(status int, body []byte) error {
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return ErrTokenInvalid
	case status == http.StatusTooManyRequests:
		return ErrRateLimited
	}
	return fmt.Errorf("%w: status=%d body=%s", ErrUpstream, status, truncate(body, 200))
}

func truncate(b []byte, n int) string {
	s := string(b)
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
