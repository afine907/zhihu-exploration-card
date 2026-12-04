package zhihu

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

func testClient(t *testing.T, handler http.HandlerFunc) (*Client, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	cfg := Config{
		AppID: "200", AppKey: "key", AccessSecret: "secret",
		Endpoints: Endpoints{
			Authorize: srv.URL + "/authorize",
			Token:     srv.URL + "/access_token",
			User:      srv.URL + "/user",
			Gateway:   srv.URL,
		},
	}
	return New(cfg), srv
}

func TestAuthorizeURLEncodesParams(t *testing.T) {
	c, _ := testClient(t, func(http.ResponseWriter, *http.Request) {})
	got := c.AuthorizeURL("https://ec.example.com/api/v1/auth/zhihu/callback?x=1", "st/ate")
	if !strings.HasPrefix(got, "http://") {
		t.Fatalf("unexpected scheme: %s", got)
	}
	for _, want := range []string{"app_id=200", "response_type=code", "state=st%2Fate", "redirect_uri="} {
		if !strings.Contains(got, want) {
			t.Fatalf("authorize url missing %q: %s", want, got)
		}
	}
	// redirect_uri 必须整体编码，查询里的 ? 与 & 不能原样泄漏
	if strings.Contains(got, "callback?x=1") {
		t.Fatalf("redirect_uri not encoded: %s", got)
	}
}

func TestExchangePostsFormAndParsesToken(t *testing.T) {
	var gotForm url.Values
	c, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s", r.Method)
		}
		if ct := r.Header.Get("Content-Type"); ct != "application/x-www-form-urlencoded" {
			t.Errorf("content-type = %s", ct)
		}
		_ = r.ParseForm()
		gotForm = r.PostForm
		_, _ = io.WriteString(w, `{"access_token":"tok-1","token_type":"Bearer","expires_in":3600}`)
	})

	tok, err := c.Exchange(context.Background(), "code-1", "https://ec.example.com/cb")
	if err != nil {
		t.Fatalf("exchange: %v", err)
	}
	if tok.AccessToken != "tok-1" || tok.ExpiresIn != 3600 {
		t.Fatalf("token = %+v", tok)
	}
	for k, want := range map[string]string{
		"app_id": "200", "app_key": "key", "grant_type": "authorization_code",
		"redirect_uri": "https://ec.example.com/cb", "code": "code-1",
	} {
		if got := gotForm.Get(k); got != want {
			t.Fatalf("form[%s] = %q, want %q", k, got, want)
		}
	}
}

func TestExchangeRejectsUnauthorized(t *testing.T) {
	c, _ := testClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"code":401,"message":"bad code"}`)
	})
	if _, err := c.Exchange(context.Background(), "bad", "https://x/cb"); !errors.Is(err, ErrTokenInvalid) {
		t.Fatalf("err = %v, want ErrTokenInvalid", err)
	}
}

func TestUserAcceptsRawAndEnvelopedPayload(t *testing.T) {
	cases := map[string]string{
		"raw": `{"uid":969570047710216200,"hash_id":"h1","fullname":"小明","headline":"简介",
		         "avatar_path":"https://picx.zhimg.com/a.jpg","gender":"male"}`,
		"enveloped": `{"code":20000,"message":"success","data":{"uid":969570047710216200,
		         "hash_id":"h1","fullname":"小明","headline":"简介","avatar_path":"https://picx.zhimg.com/a.jpg"}}`,
	}
	for name, payload := range cases {
		t.Run(name, func(t *testing.T) {
			c, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				if got := r.Header.Get("Authorization"); got != "Bearer oauth-token" {
					t.Fatalf("authorization = %q", got)
				}
				_, _ = io.WriteString(w, payload)
			})
			p, err := c.User(context.Background(), "oauth-token")
			if err != nil {
				t.Fatalf("user: %v", err)
			}
			if p.Fullname != "小明" || p.AvatarURL == "" {
				t.Fatalf("profile = %+v", p)
			}
			// uid 超过 int64 之外的 JS 安全整数范围时，必须无损保留
			if p.UID != "969570047710216200" {
				t.Fatalf("uid lost precision: %q", p.UID)
			}
		})
	}
}

func TestUserRejectsMissingUID(t *testing.T) {
	c, _ := testClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"code":404,"data":"User don't exist"}`)
	})
	if _, err := c.User(context.Background(), "tok"); !errors.Is(err, ErrUpstream) {
		t.Fatalf("err = %v, want ErrUpstream", err)
	}
}

func TestFolloweesSendsAuthHeadersAndPaging(t *testing.T) {
	c, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/user/followees" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer secret" {
			t.Errorf("authorization = %q", got)
		}
		if got := r.Header.Get("X-OAuth-Token"); got != "user-oauth" {
			t.Errorf("x-oauth-token = %q", got)
		}
		ts, err := strconv.ParseInt(r.Header.Get("X-Request-Timestamp"), 10, 64)
		if err != nil || ts < 1_600_000_000 {
			t.Errorf("x-request-timestamp invalid: %q", r.Header.Get("X-Request-Timestamp"))
		}
		if got := r.URL.Query().Get("Offset"); got != "20" {
			t.Errorf("offset = %q", got)
		}
		if got := r.URL.Query().Get("Limit"); got != "10" {
			t.Errorf("limit = %q", got)
		}
		_, _ = io.WriteString(w, `{"Code":0,"Message":"success","Data":{"Items":[
			{"Fullname":"知乎日报","UrlToken":"t","Url":"https://zhihu.com/people/t",
			 "AvatarUrl":"https://pic1.zhimg.com/a.jpg","Headline":"简介","Gender":1,"FollowerCount":398489115}
		],"Paging":{"IsEnd":false,"NextOffset":"30","Totals":57}}}`)
	})

	got, err := c.Followees(context.Background(), "user-oauth", 20, 10)
	if err != nil {
		t.Fatalf("followees: %v", err)
	}
	if len(got.Items) != 1 || got.Items[0].Fullname != "知乎日报" {
		t.Fatalf("items = %+v", got.Items)
	}
	if got.Paging.IsEnd || got.Paging.NextOffset != "30" || got.Paging.Totals != 57 {
		t.Fatalf("paging = %+v", got.Paging)
	}
}

func TestContentsDefaultsAndLimitClamp(t *testing.T) {
	c, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("ContentType") != "all" {
			t.Errorf("contentType = %q", q.Get("ContentType"))
		}
		if q.Get("Limit") != "50" {
			t.Errorf("limit should clamp to 50, got %q", q.Get("Limit"))
		}
		_, _ = io.WriteString(w, `{"Code":0,"Data":{"Items":[{"ContentType":"answer",
			"Url":"https://www.zhihu.com/answer/1","CreatedAt":1700000000,"LikeCount":3,
			"CommentCount":1,"FavoriteCount":0,"Title":"标题","Summary":"摘要"}],
			"Paging":{"IsEnd":true,"Totals":1}}}`)
	})
	got, err := c.Contents(context.Background(), "tok", "", 0, 999)
	if err != nil {
		t.Fatalf("contents: %v", err)
	}
	if len(got.Items) != 1 || got.Items[0].Title != "标题" {
		t.Fatalf("items = %+v", got.Items)
	}
}

func TestListErrorCodeMapping(t *testing.T) {
	cases := map[int]error{
		20001: ErrTokenInvalid,
		30001: ErrRateLimited,
		30002: ErrRateLimited,
		90001: ErrUpstream,
	}
	for code, want := range cases {
		t.Run(strconv.Itoa(code), func(t *testing.T) {
			c, _ := testClient(t, func(w http.ResponseWriter, _ *http.Request) {
				body, _ := json.Marshal(map[string]any{"Code": code, "Message": "x", "Data": map[string]any{}})
				_, _ = w.Write(body)
			})
			_, err := c.Followees(context.Background(), "tok", 0, 20)
			if !errors.Is(err, want) {
				t.Fatalf("err = %v, want %v", err, want)
			}
		})
	}
}

func TestListRequiresAccessSecret(t *testing.T) {
	c := New(Config{Endpoints: DefaultEndpoints()})
	if _, err := c.Followees(context.Background(), "tok", 0, 20); !errors.Is(err, ErrAuthMissing) {
		t.Fatalf("err = %v, want ErrAuthMissing", err)
	}
}

func TestConfigDefaultsAndEnvOverride(t *testing.T) {
	t.Setenv("ZHIHU_OAUTH_APP_ID", "")
	t.Setenv("ZHIHU_OAUTH_APP_KEY", "env-key")
	t.Setenv("ZHIHU_ACCESS_SECRET", "env-secret")
	cfg := ConfigFromEnv()
	if cfg.AppKey != "env-key" || cfg.AccessSecret != "env-secret" {
		t.Fatalf("env override failed: %+v", cfg)
	}
	if cfg.AppID != BuiltinAppID {
		t.Fatalf("appID = %q, want builtin %q", cfg.AppID, BuiltinAppID)
	}
	if !cfg.UserDataReady() {
		t.Fatal("UserDataReady should be true with secret")
	}
}
