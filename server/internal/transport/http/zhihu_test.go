package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
	sqlitestore "github.com/afine907/zhihu-exploration-card/server/internal/store/sqlite"
	"github.com/afine907/zhihu-exploration-card/server/internal/zhihu"
)

// fakeZhihu 替换真实知乎客户端：回调流程与错误映射可以脱离外网验证。
type fakeZhihu struct {
	token       *zhihu.Token
	profile     *zhihu.Profile
	exchangeErr error
	userErr     error
	listErr     error
	followees   []zhihu.Followee
	contents    []zhihu.Content
	paging      zhihu.Paging
	gotOAuth    string
	gotOffset   int64
	gotLimit    int64
}

func (f *fakeZhihu) AuthorizeURL(redirectURI, state string) string {
	return "https://openapi.zhihu.com/authorize?redirect_uri=" + url.QueryEscape(redirectURI) +
		"&app_id=200&response_type=code&state=" + url.QueryEscape(state)
}

func (f *fakeZhihu) Exchange(context.Context, string, string) (*zhihu.Token, error) {
	if f.exchangeErr != nil {
		return nil, f.exchangeErr
	}
	return f.token, nil
}

func (f *fakeZhihu) User(context.Context, string) (*zhihu.Profile, error) {
	if f.userErr != nil {
		return nil, f.userErr
	}
	return f.profile, nil
}

func (f *fakeZhihu) Followees(_ context.Context, oauthToken string, offset, limit int64) (zhihu.List[zhihu.Followee], error) {
	f.gotOAuth, f.gotOffset, f.gotLimit = oauthToken, offset, limit
	if f.listErr != nil {
		return zhihu.List[zhihu.Followee]{}, f.listErr
	}
	return zhihu.List[zhihu.Followee]{Items: f.followees, Paging: f.paging}, nil
}

func (f *fakeZhihu) Contents(_ context.Context, oauthToken, _ string, offset, limit int64) (zhihu.List[zhihu.Content], error) {
	f.gotOAuth, f.gotOffset, f.gotLimit = oauthToken, offset, limit
	if f.listErr != nil {
		return zhihu.List[zhihu.Content]{}, f.listErr
	}
	return zhihu.List[zhihu.Content]{Items: f.contents, Paging: f.paging}, nil
}

type zhihuEnv struct {
	srv  *httptest.Server
	repo *sqlitestore.Repo
	fake *fakeZhihu
	jar  []*http.Cookie
}

func newZhihuEnv(t *testing.T, cfg zhihu.Config) *zhihuEnv {
	t.Helper()
	repo, err := sqlitestore.NewInMemory()
	if err != nil {
		t.Fatal(err)
	}
	fake := &fakeZhihu{
		token: &zhihu.Token{AccessToken: "oauth-token-1", TokenType: "Bearer", ExpiresIn: 3600},
		profile: &zhihu.Profile{UID: "969570047710216200", HashID: "h1", Fullname: "小明",
			AvatarURL: "https://picx.zhimg.com/a.jpg", Headline: "一句话介绍"},
		followees: []zhihu.Followee{{Fullname: "知乎日报", URLToken: "t", FollowerCount: 398489115}},
		contents:  []zhihu.Content{{ContentType: "answer", Title: "标题", URL: "https://www.zhihu.com/answer/1"}},
		paging:    zhihu.Paging{IsEnd: false, NextOffset: "20", Totals: 57},
	}
	r := NewRouter(Deps{Repo: repo, Zhihu: fake, ZhihuConfig: cfg})
	srv := httptest.NewServer(r)
	t.Cleanup(func() { srv.Close(); _ = repo.Close() })
	return &zhihuEnv{srv: srv, repo: repo, fake: fake}
}

func (e *zhihuEnv) get(t *testing.T, path string, follow bool) (*http.Response, map[string]any) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, e.srv.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Origin", e.srv.URL)
	for _, c := range e.jar {
		req.AddCookie(c)
	}
	client := &http.Client{}
	if !follow {
		client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	for _, c := range resp.Cookies() {
		e.jar = append(e.jar, c)
	}
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp, out
}

func (e *zhihuEnv) login(t *testing.T) {
	t.Helper()
	resp, _ := e.get(t, "/api/v1/auth/zhihu/callback?authorization_code=code-1&format=json", true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("callback status = %d", resp.StatusCode)
	}
}

func TestZhihuAuthorizeRedirectsToProvider(t *testing.T) {
	env := newZhihuEnv(t, zhihu.Config{AppID: "200", AppKey: "key", AccessSecret: "secret"})
	resp, _ := env.get(t, "/api/v1/auth/zhihu/authorize", false)
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("status = %d, want 302", resp.StatusCode)
	}
	loc := resp.Header.Get("Location")
	for _, want := range []string{"app_id=200", "response_type=code", "state="} {
		if !strings.Contains(loc, want) {
			t.Fatalf("location missing %q: %s", want, loc)
		}
	}
	var found bool
	for _, c := range resp.Cookies() {
		if c.Name == zhihuStateCookie && c.Value != "" {
			found = true
		}
	}
	if !found {
		t.Fatal("state cookie not set")
	}
}

func TestZhihuAuthorizeWithoutCredentialsReturns503(t *testing.T) {
	env := newZhihuEnv(t, zhihu.Config{AppID: "200"}) // 缺 AppKey
	resp, body := env.get(t, "/api/v1/auth/zhihu/authorize", false)
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", resp.StatusCode)
	}
	if num(body, "code") != CodeZhihuNotConfigured {
		t.Fatalf("code = %v", body["code"])
	}
}

func TestZhihuCallbackCreatesSessionAndStoresAccount(t *testing.T) {
	env := newZhihuEnv(t, zhihu.Config{AppID: "200", AppKey: "key", AccessSecret: "secret"})
	resp, _ := env.get(t, "/api/v1/auth/zhihu/callback?authorization_code=code-1", false)
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != zhihuLandingPath {
		t.Fatalf("status=%d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}

	// 会话建立后 /me 必须带出知乎身份
	_, me := env.get(t, "/api/v1/me", true)
	data, _ := me["data"].(map[string]any)
	if data["nickname"] != "小明" || data["zhihuLinked"] != true {
		t.Fatalf("me = %+v", data)
	}

	acc, err := env.repo.GetZhihuAccount(context.Background(), int64(data["userId"].(float64)))
	if err != nil {
		t.Fatalf("account not stored: %v", err)
	}
	if acc.AccessToken != "oauth-token-1" || acc.UID != "969570047710216200" {
		t.Fatalf("account = %+v", acc)
	}
}

func TestZhihuCallbackJsonReturnsProfile(t *testing.T) {
	env := newZhihuEnv(t, zhihu.Config{AppID: "200", AppKey: "key", AccessSecret: "secret"})
	_, body := env.get(t, "/api/v1/auth/zhihu/callback?code=code-1&format=json", true)
	data, _ := body["data"].(map[string]any)
	if data["linked"] != true {
		t.Fatalf("body = %+v", body)
	}
	prof, _ := data["profile"].(map[string]any)
	if prof["fullname"] != "小明" {
		t.Fatalf("profile = %+v", prof)
	}
	if _, leaked := prof["accessToken"]; leaked {
		t.Fatal("access token must never be returned to the client")
	}
}

func TestZhihuCallbackStateMismatchRejected(t *testing.T) {
	env := newZhihuEnv(t, zhihu.Config{AppID: "200", AppKey: "key", AccessSecret: "secret"})
	env.jar = append(env.jar, &http.Cookie{Name: zhihuStateCookie, Value: "cookie-state"})
	resp, body := env.get(t, "/api/v1/auth/zhihu/callback?authorization_code=c&state=other", false)
	if resp.StatusCode != http.StatusUnauthorized || num(body, "code") != CodeOAuthStateInvalid {
		t.Fatalf("status=%d body=%+v", resp.StatusCode, body)
	}
}

func TestZhihuCallbackMapsProviderErrors(t *testing.T) {
	t.Run("token invalid", func(t *testing.T) {
		env := newZhihuEnv(t, zhihu.Config{AppID: "200", AppKey: "key", AccessSecret: "s"})
		env.fake.exchangeErr = zhihu.ErrTokenInvalid
		resp, body := env.get(t, "/api/v1/auth/zhihu/callback?authorization_code=c&format=json", true)
		if resp.StatusCode != http.StatusUnauthorized || num(body, "code") != CodeOAuthFailed {
			t.Fatalf("status=%d body=%+v", resp.StatusCode, body)
		}
	})
	t.Run("upstream down", func(t *testing.T) {
		env := newZhihuEnv(t, zhihu.Config{AppID: "200", AppKey: "key", AccessSecret: "s"})
		env.fake.userErr = errors.New("boom")
		resp, body := env.get(t, "/api/v1/auth/zhihu/callback?authorization_code=c&format=json", true)
		if resp.StatusCode != http.StatusBadGateway || num(body, "code") != CodeUpstream {
			t.Fatalf("status=%d body=%+v", resp.StatusCode, body)
		}
	})
}

func TestZhihuFolloweesPaginationAndHeaders(t *testing.T) {
	env := newZhihuEnv(t, zhihu.Config{AppID: "200", AppKey: "key", AccessSecret: "secret"})
	env.login(t)

	_, body := env.get(t, "/api/v1/zhihu/followees?offset=20&limit=10", true)
	if env.fake.gotOffset != 20 || env.fake.gotLimit != 10 {
		t.Fatalf("offset/limit = %d/%d", env.fake.gotOffset, env.fake.gotLimit)
	}
	if env.fake.gotOAuth != "oauth-token-1" {
		t.Fatalf("oauth token = %q", env.fake.gotOAuth)
	}
	data, _ := body["data"].(map[string]any)
	if data["items"] == nil {
		t.Fatalf("body = %+v", body)
	}
	paging, _ := data["paging"].(map[string]any)
	if paging["nextOffset"] != "20" || paging["totals"] != float64(57) {
		t.Fatalf("paging = %+v", paging)
	}
}

func TestZhihuContentsAcceptsContentType(t *testing.T) {
	env := newZhihuEnv(t, zhihu.Config{AppID: "200", AppKey: "key", AccessSecret: "secret"})
	env.login(t)
	resp, body := env.get(t, "/api/v1/zhihu/contents?contentType=answer", true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	data, _ := body["data"].(map[string]any)
	if data["items"] == nil {
		t.Fatalf("body = %+v", body)
	}
	if resp, _ := env.get(t, "/api/v1/zhihu/contents?contentType=bad", true); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad contentType status = %d", resp.StatusCode)
	}
}

func TestZhihuFolloweesRequiresLinkAndSecret(t *testing.T) {
	t.Run("guest", func(t *testing.T) {
		env := newZhihuEnv(t, zhihu.Config{AppID: "200", AppKey: "key", AccessSecret: "secret"})
		req, _ := http.NewRequest(http.MethodPost, env.srv.URL+"/api/v1/auth/guest", strings.NewReader(`{"deviceId":"d1"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", env.srv.URL)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		env.jar = resp.Cookies()
		resp.Body.Close()

		r2, body := env.get(t, "/api/v1/zhihu/followees", true)
		if r2.StatusCode != http.StatusForbidden || num(body, "code") != CodeZhihuNotLinked {
			t.Fatalf("status=%d body=%+v", r2.StatusCode, body)
		}
	})

	t.Run("no access secret", func(t *testing.T) {
		env := newZhihuEnv(t, zhihu.Config{AppID: "200", AppKey: "key"})
		env.login(t)
		r2, body := env.get(t, "/api/v1/zhihu/followees", true)
		if r2.StatusCode != http.StatusServiceUnavailable || num(body, "code") != CodeZhihuNotConfigured {
			t.Fatalf("status=%d body=%+v", r2.StatusCode, body)
		}
	})
}

func TestZhihuExpiredTokenRejected(t *testing.T) {
	env := newZhihuEnv(t, zhihu.Config{AppID: "200", AppKey: "key", AccessSecret: "secret"})
	env.login(t)
	_, me := env.get(t, "/api/v1/me", true)
	data := me["data"].(map[string]any)
	uid := int64(data["userId"].(float64))

	acc, err := env.repo.GetZhihuAccount(context.Background(), uid)
	if err != nil {
		t.Fatal(err)
	}
	acc.TokenExpiresAt = time.Now().Add(-time.Minute)
	if err := env.repo.UpsertZhihuAccount(context.Background(), *acc); err != nil {
		t.Fatal(err)
	}

	r2, body := env.get(t, "/api/v1/zhihu/followees", true)
	if r2.StatusCode != http.StatusUnauthorized || num(body, "code") != CodeOAuthFailed {
		t.Fatalf("status=%d body=%+v", r2.StatusCode, body)
	}
}

func TestZhihuProfileForGuestReturnsLinkedFalse(t *testing.T) {
	env := newZhihuEnv(t, zhihu.Config{AppID: "200", AppKey: "key", AccessSecret: "secret"})
	req, _ := http.NewRequest(http.MethodPost, env.srv.URL+"/api/v1/auth/guest", strings.NewReader(`{"deviceId":"d2"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", env.srv.URL)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	env.jar = resp.Cookies()
	resp.Body.Close()

	_, body := env.get(t, "/api/v1/me/profile", true)
	data := body["data"].(map[string]any)
	if data["linked"] != false || data["userDataReady"] != true {
		t.Fatalf("body = %+v", body)
	}
}

var _ = domain.ErrZhihuNotLinked

// 知乎平台上登记的 redirect_uri 只有站点源（不带路径），授权完成会回到
// "/?authorization_code=…"。必须在 SPA 回退成 index.html 之前把它交给回调处理器，
// 否则浏览器只拿到首页、授权码被丢掉，表现为「授权后什么都没发生」。
func TestZhihuCallbackAtSiteRoot(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<!doctype html><title>spa</title>"), 0o644); err != nil {
		t.Fatal(err)
	}
	repo, err := sqlitestore.NewInMemory()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	fake := &fakeZhihu{
		token:   &zhihu.Token{AccessToken: "oauth-token-root", TokenType: "Bearer", ExpiresIn: 3600},
		profile: &zhihu.Profile{UID: "1", Fullname: "小明", AvatarURL: "https://picx.zhimg.com/a.jpg"},
	}
	srv := httptest.NewServer(NewRouter(Deps{
		Repo: repo, Zhihu: fake, WebDir: dir,
		ZhihuConfig: zhihu.Config{AppID: "200", AppKey: "key", RedirectURI: "https://ec.example.com"},
	}))
	t.Cleanup(srv.Close)

	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Get(srv.URL + "/?authorization_code=code-root&state=st")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != zhihuLandingPath {
		t.Fatalf("status=%d location=%q, want 302 -> %s", resp.StatusCode, resp.Header.Get("Location"), zhihuLandingPath)
	}
	var sess bool
	for _, ck := range resp.Cookies() {
		if ck.Name == sessCookie && ck.Value != "" {
			sess = true
		}
	}
	if !sess {
		t.Fatalf("root callback must issue a session cookie, got %v", resp.Cookies())
	}

	// 普通首页请求仍然拿 SPA 文档，不能被回调分支吃掉。
	home, err := client.Get(srv.URL + "/today")
	if err != nil {
		t.Fatal(err)
	}
	defer home.Body.Close()
	if home.StatusCode != http.StatusOK {
		t.Fatalf("spa fallback status = %d", home.StatusCode)
	}
}
