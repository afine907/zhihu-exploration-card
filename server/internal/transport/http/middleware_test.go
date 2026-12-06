package httpapi

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	sqlitestore "github.com/afine907/zhihu-exploration-card/server/internal/store/sqlite"
)

func init() { gin.SetMode(gin.TestMode) }

func doRequest(t *testing.T, h http.Handler, method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decodeEnvelope(t *testing.T, raw []byte) Envelope {
	t.Helper()
	var env Envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("decode envelope: %v (%s)", err, string(raw))
	}
	return env
}

// 超过阈值的 JSON 响应必须 gzip 压缩，并带 Vary。
func TestGzipCompressesLargeJSON(t *testing.T) {
	r := gin.New()
	r.Use(gzipMW())
	payload := strings.Repeat("知识", 2048)
	r.GET("/big", func(c *gin.Context) {
		c.Data(http.StatusOK, "application/json; charset=utf-8", []byte(`{"data":"`+payload+`"}`))
	})

	rec := doRequest(t, r, http.MethodGet, "/big", "", map[string]string{"Accept-Encoding": "gzip"})
	if got := rec.Header().Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", got)
	}
	if !strings.Contains(rec.Header().Get("Vary"), "Accept-Encoding") {
		t.Fatalf("missing Vary: Accept-Encoding, got %q", rec.Header().Get("Vary"))
	}
	zr, err := gzip.NewReader(bytes.NewReader(rec.Body.Bytes()))
	if err != nil {
		t.Fatalf("gzip reader: %v", err)
	}
	defer zr.Close()
	plain, err := io.ReadAll(zr)
	if err != nil {
		t.Fatalf("gunzip: %v", err)
	}
	if !strings.Contains(string(plain), payload) {
		t.Fatal("解压后的内容与原始响应不一致")
	}
}

// 小于 1 KB 的响应保持明文，避免小响应因 gzip 头变大。
func TestGzipSkipsSmallBody(t *testing.T) {
	r := gin.New()
	r.Use(gzipMW())
	r.GET("/small", func(c *gin.Context) {
		c.Data(http.StatusOK, "application/json", []byte(`{"ok":true}`))
	})
	rec := doRequest(t, r, http.MethodGet, "/small", "", map[string]string{"Accept-Encoding": "gzip"})
	if got := rec.Header().Get("Content-Encoding"); got != "" {
		t.Fatalf("Content-Encoding = %q, want empty", got)
	}
	if rec.Body.String() != `{"ok":true}` {
		t.Fatalf("body = %q", rec.Body.String())
	}
	if !strings.Contains(rec.Header().Get("Vary"), "Accept-Encoding") {
		t.Fatal("即使不压缩也应声明 Vary")
	}
}

func TestGzipRespectsEncodingAndContentType(t *testing.T) {
	large := strings.Repeat("x", 4096)
	cases := []struct {
		name        string
		accept      string
		contentType string
		preEncoded  bool
		wantGzip    bool
	}{
		{"no-accept-encoding", "", "application/json", false, false},
		{"gzip-q-zero", "gzip;q=0", "application/json", false, false},
		{"already-encoded", "gzip", "application/json", true, false},
		{"binary", "gzip", "image/png", false, false},
		{"sse", "gzip", "text/event-stream", false, false},
		{"css", "gzip", "text/css", false, true},
		{"svg", "gzip", "image/svg+xml", false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := gin.New()
			r.Use(gzipMW())
			r.GET("/x", func(c *gin.Context) {
				if tc.preEncoded {
					c.Header("Content-Encoding", "br")
				}
				c.Data(http.StatusOK, tc.contentType, []byte(large))
			})
			headers := map[string]string{}
			if tc.accept != "" {
				headers["Accept-Encoding"] = tc.accept
			}
			rec := doRequest(t, r, http.MethodGet, "/x", "", headers)
			gotGzip := rec.Header().Get("Content-Encoding") == "gzip"
			if gotGzip != tc.wantGzip {
				t.Fatalf("gzip = %v (Content-Encoding=%q), want %v", gotGzip, rec.Header().Get("Content-Encoding"), tc.wantGzip)
			}
			if !tc.wantGzip && rec.Body.Len() != len(large) {
				t.Fatalf("plain body length = %d, want %d", rec.Body.Len(), len(large))
			}
		})
	}
}

// 204/304 没有响应体，不应写入 Content-Encoding。
func TestGzipSkipsNoContent(t *testing.T) {
	r := gin.New()
	r.Use(gzipMW())
	r.GET("/empty", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	rec := doRequest(t, r, http.MethodGet, "/empty", "", map[string]string{"Accept-Encoding": "gzip"})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := rec.Header().Get("Content-Encoding"); got != "" {
		t.Fatalf("Content-Encoding = %q, want empty", got)
	}
}

// 超时中间件必须在尚未写响应时返回 503 + 50301。
func TestTimeoutMiddlewareReturns503(t *testing.T) {
	t.Setenv("REQUEST_TIMEOUT", "20ms")
	r := gin.New()
	r.Use(traceMW(), timeoutMW(requestTimeoutFromEnv()))
	r.GET("/slow", func(c *gin.Context) {
		<-c.Request.Context().Done()
	})
	rec := doRequest(t, r, http.MethodGet, "/slow", "", nil)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503 (%s)", rec.Code, rec.Body.String())
	}
	env := decodeEnvelope(t, rec.Body.Bytes())
	if env.Code != codeDependencyDown {
		t.Fatalf("code = %d, want %d", env.Code, codeDependencyDown)
	}
	if env.TraceID == "" {
		t.Fatal("超时响应应带 traceId")
	}
}

func TestRequestTimeoutFromEnv(t *testing.T) {
	cases := []struct {
		raw  string
		want time.Duration
	}{
		{"", requestTimeoutDefault},
		{"1500ms", 1500 * time.Millisecond},
		{"2s", 2 * time.Second},
		{"not-a-duration", requestTimeoutDefault},
		{"-1s", requestTimeoutDefault},
		{"0s", requestTimeoutDefault},
	}
	for _, tc := range cases {
		t.Run(tc.raw, func(t *testing.T) {
			t.Setenv("REQUEST_TIMEOUT", tc.raw)
			if got := requestTimeoutFromEnv(); got != tc.want {
				t.Fatalf("requestTimeoutFromEnv() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestMaxBodyBytesFromEnv(t *testing.T) {
	cases := []struct {
		raw  string
		want int64
	}{
		{"", defaultMaxBodyBytes},
		{"128", 128},
		{"0", defaultMaxBodyBytes},
		{"-1", defaultMaxBodyBytes},
		{"abc", defaultMaxBodyBytes},
	}
	for _, tc := range cases {
		t.Run(tc.raw, func(t *testing.T) {
			t.Setenv("MAX_BODY_BYTES", tc.raw)
			if got := maxBodyBytesFromEnv(); got != tc.want {
				t.Fatalf("maxBodyBytesFromEnv() = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestBodyLimitRejectsOversizedWrite(t *testing.T) {
	r := gin.New()
	r.Use(bodyLimitMW(32))
	r.POST("/write", func(c *gin.Context) { c.Status(http.StatusNoContent) })

	// Content-Length 已知：预检直接拒绝。
	rec := doRequest(t, r, http.MethodPost, "/write", strings.Repeat("a", 64), nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (%s)", rec.Code, rec.Body.String())
	}
	if env := decodeEnvelope(t, rec.Body.Bytes()); env.Code != CodeInvalidParam {
		t.Fatalf("code = %d, want %d", env.Code, CodeInvalidParam)
	}

	// Content-Length 未知（chunked）：MaxBytesReader 在读满上限后拒绝。
	req := httptest.NewRequest(http.MethodPost, "/write", strings.NewReader(strings.Repeat("b", 64)))
	req.ContentLength = -1
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("chunked status = %d, want 400 (%s)", rec.Code, rec.Body.String())
	}
}

func TestBodyLimitAllowsSmallBodyAndNonWriteMethods(t *testing.T) {
	r := gin.New()
	r.Use(bodyLimitMW(16))
	r.POST("/write", func(c *gin.Context) {
		raw, _ := io.ReadAll(c.Request.Body)
		c.String(http.StatusOK, string(raw))
	})
	rec := doRequest(t, r, http.MethodPost, "/write", "hello", nil)
	if rec.Code != http.StatusOK || rec.Body.String() != "hello" {
		t.Fatalf("small body: %d %q", rec.Code, rec.Body.String())
	}

	r.GET("/read", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	rec = doRequest(t, r, http.MethodGet, "/read", strings.Repeat("x", 64), nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("GET 不应被请求体限制，got %d", rec.Code)
	}
}

// NewRouter 必须把超时/请求体上限只挂在 /api/v1：探针不读这些环境变量。
func TestRouterMountsAPIGuards(t *testing.T) {
	t.Setenv("REQUEST_TIMEOUT", "1ns")
	t.Setenv("MAX_BODY_BYTES", "16")
	repo, err := sqlitestore.NewInMemory()
	if err != nil {
		t.Fatalf("init sqlite: %v", err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	r := NewRouter(Deps{Repo: repo})

	rec := doRequest(t, r, http.MethodGet, "/healthz", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("/healthz 不应受 API 超时影响，got %d (%s)", rec.Code, rec.Body.String())
	}

	rec = doRequest(t, r, http.MethodPost, "/api/v1/auth/guest", `{"deviceId":"dev-over-limit"}`, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("超限写请求应 400，got %d (%s)", rec.Code, rec.Body.String())
	}
	if env := decodeEnvelope(t, rec.Body.Bytes()); env.Code != CodeInvalidParam {
		t.Fatalf("code = %d, want %d", env.Code, CodeInvalidParam)
	}
}

// 限流器必须在窗口过去后清掉空桶，同时保持原有固定窗口计数语义。
func TestRateLimiterSweepsExpiredBuckets(t *testing.T) {
	l := newRateLimiter(2, time.Second)
	base := time.Now()

	if !l.allow("a", base) || !l.allow("a", base) {
		t.Fatal("前两次应放行")
	}
	if l.allow("a", base) {
		t.Fatal("窗口内第三次应拒绝")
	}

	// 超过窗口后访问新 key，顺带清理 a 的空桶。
	if !l.allow("b", base.Add(2*time.Second)) {
		t.Fatal("新窗口应放行")
	}
	l.mu.Lock()
	_, exists := l.hits["a"]
	l.mu.Unlock()
	if exists {
		t.Fatal("过期 key 应被清理")
	}

	// 固定窗口语义不变：新窗口内 b 仍受同一 limit 约束。
	now := base.Add(2100 * time.Millisecond)
	if !l.allow("b", now) {
		t.Fatal("新窗口第二次应放行")
	}
	if l.allow("b", now) {
		t.Fatal("新窗口第三次仍应拒绝")
	}
}
