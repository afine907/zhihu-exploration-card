package httpapi

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const (
	ctxTraceID = "traceId"
	ctxUserID  = "userId"
	sessCookie = "ec_sess"
)

// ---------- trace ----------

func traceMW() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := uuid.NewString()
		c.Set(ctxTraceID, id)
		c.Header("X-Trace-Id", id)
		c.Next()
	}
}

// ---------- 请求超时 ----------

const (
	// requestTimeoutDefault 默认 3s：既要兜住慢查询/上游抖动，又不能误杀正常的连抽请求。
	requestTimeoutDefault = 3 * time.Second
	// codeDependencyDown 沿用设计文档错误表 503 / 50301（ERR_DEPENDENCY_DOWN，服务暂不可用）。
	// 请求超时属于「本次请求无法在预算内完成」，复用该码避免前端新增分支。
	codeDependencyDown = 50301
)

// requestTimeoutFromEnv 读取 REQUEST_TIMEOUT（time.ParseDuration），非法值回退默认值。
func requestTimeoutFromEnv() time.Duration {
	raw := strings.TrimSpace(os.Getenv("REQUEST_TIMEOUT"))
	if raw == "" {
		return requestTimeoutDefault
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return requestTimeoutDefault
	}
	return d
}

// timeoutMW 只挂到 /api/v1 分组：/healthz、/readyz 与静态资源不应被业务超时预算影响。
// 通过 c.Request.WithContext 把带 deadline 的 Context 传给 service 与数据库调用。
func timeoutMW(timeout time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), timeout)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		c.Next()
		// handler 已经写出响应时无法安全改写状态码（例如数据库先返回了错误），
		// 只在「超时且尚未写响应」时返回统一的 503。
		if errors.Is(ctx.Err(), context.DeadlineExceeded) && !c.Writer.Written() {
			failWith(c, http.StatusServiceUnavailable, codeDependencyDown, "请求超时，请稍后重试")
			c.Abort()
		}
	}
}

// ---------- 请求体大小限制 ----------

const defaultMaxBodyBytes int64 = 64 << 10 // 64 KB

// maxBodyBytesFromEnv 读取 MAX_BODY_BYTES（字节数），非法值回退 64 KB。
func maxBodyBytesFromEnv() int64 {
	raw := strings.TrimSpace(os.Getenv("MAX_BODY_BYTES"))
	if raw == "" {
		return defaultMaxBodyBytes
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n <= 0 {
		return defaultMaxBodyBytes
	}
	return n
}

// bodyLimitMW 只限制写接口（POST/PUT/PATCH）。先用 MaxBytesReader 兜住 chunked
// 请求，再在进入业务前预读上限内字节：
//   - 有些 handler（如抽卡）会忽略 ShouldBindJSON 的错误，必须在这里直接拒绝；
//   - 预读上限很小（默认 64 KB），换来所有写接口行为一致。
func bodyLimitMW(limit int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		switch c.Request.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch:
		default:
			c.Next()
			return
		}
		if c.Request.ContentLength > limit {
			failWith(c, http.StatusBadRequest, CodeInvalidParam, "请求体过大")
			c.Abort()
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
		raw, err := io.ReadAll(c.Request.Body)
		if err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				failWith(c, http.StatusBadRequest, CodeInvalidParam, "请求体过大")
			} else {
				failWith(c, http.StatusBadRequest, CodeInvalidParam, "读取请求体失败")
			}
			c.Abort()
			return
		}
		c.Request.Body = io.NopCloser(bytes.NewReader(raw))
		c.Next()
	}
}

// ---------- gzip ----------

// gzipMinSize 小于 1 KB 的响应压缩收益为负（gzip 头开销 + CPU），保持明文。
const gzipMinSize = 1024

// gzipEnabled 支持 GZIP_ENABLED=0 关闭压缩。
//
// 生产用不到这个开关（Nginx 已经压缩），但性能 A/B 需要它：
// 若基线没有 gzip、优化侧有 gzip，浏览器测到的传输字节差异会把
// 「新增压缩」和「前端拆包/切图」两种收益混在一起，无法归因。
var gzipEnabled = !strings.EqualFold(strings.TrimSpace(os.Getenv("GZIP_ENABLED")), "0") &&
	!strings.EqualFold(strings.TrimSpace(os.Getenv("GZIP_ENABLED")), "false")

func gzipMW() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !gzipEnabled || c.Request.Method == http.MethodHead || !acceptsGzip(c.GetHeader("Accept-Encoding")) {
			c.Next()
			return
		}
		addVary(c.Writer.Header(), "Accept-Encoding")
		gw := &gzipResponseWriter{ResponseWriter: c.Writer, minSize: gzipMinSize, status: http.StatusOK}
		c.Writer = gw
		defer func() {
			// handler panic 时不要提前把已缓冲内容当成 200 写出，交给外层 Recovery。
			if p := recover(); p != nil {
				panic(p)
			}
			_ = gw.Close()
		}()
		c.Next()
	}
}

// acceptsGzip 解析 Accept-Encoding，支持 q 值（q=0 表示明确不接受 gzip）。
func acceptsGzip(header string) bool {
	for _, part := range strings.Split(header, ",") {
		fields := strings.Split(part, ";")
		if !strings.EqualFold(strings.TrimSpace(fields[0]), "gzip") {
			continue
		}
		accept := true
		for _, param := range fields[1:] {
			param = strings.TrimSpace(param)
			if len(param) < 2 || !strings.EqualFold(param[:2], "q=") {
				continue
			}
			if q, err := strconv.ParseFloat(strings.TrimSpace(param[2:]), 64); err == nil && q <= 0 {
				accept = false
			}
		}
		if accept {
			return true
		}
	}
	return false
}

// addVary 追加 Vary，避免与 handler 自己写入的 Vary 互相覆盖。
func addVary(h http.Header, value string) {
	for _, existing := range h.Values("Vary") {
		for _, token := range strings.Split(existing, ",") {
			if strings.EqualFold(strings.TrimSpace(token), value) {
				return
			}
		}
	}
	h.Add("Vary", value)
}

// compressibleContentType 只压缩文本类响应；SSE（text/event-stream）与二进制资源一律跳过。
func compressibleContentType(ct string) bool {
	if i := strings.IndexByte(ct, ';'); i >= 0 {
		ct = ct[:i]
	}
	switch strings.ToLower(strings.TrimSpace(ct)) {
	case "application/json", "application/javascript", "text/javascript",
		"text/css", "text/html", "application/xhtml+xml",
		"image/svg+xml", "application/xml", "text/xml", "application/manifest+json":
		return true
	}
	return false
}

// gzipResponseWriter 先缓冲到阈值再决定是否压缩：
//   - ≤1024 B 的响应保持明文，避免小响应变大的同时兼容 httptest.ResponseRecorder；
//   - >1024 B 时立刻创建 gzip.Writer 流式写出，不把整个大响应堆在内存里；
//   - handler 已设置 Content-Encoding、206/304/204 等场景直接透传。
type gzipResponseWriter struct {
	gin.ResponseWriter
	minSize    int
	status     int
	buf        []byte
	gz         *gzip.Writer
	headerSent bool
	compressed bool
	payload    int
}

func (w *gzipResponseWriter) WriteHeader(code int) {
	if w.headerSent {
		return
	}
	if code > 0 {
		w.status = code
	}
}

func (w *gzipResponseWriter) WriteHeaderNow() {
	if w.headerSent {
		return
	}
	w.decide(w.compressible() && len(w.buf) >= w.minSize)
}

func (w *gzipResponseWriter) Write(p []byte) (int, error) {
	n := len(p)
	w.payload += n
	if w.headerSent {
		if w.compressed {
			return w.gz.Write(p)
		}
		return w.ResponseWriter.Write(p)
	}
	w.buf = append(w.buf, p...)
	if len(w.buf) > w.minSize {
		if _, err := w.decide(w.compressible()); err != nil {
			return 0, err
		}
	}
	return n, nil
}

func (w *gzipResponseWriter) WriteString(s string) (int, error) {
	return w.Write([]byte(s))
}

func (w *gzipResponseWriter) Flush() {
	// 显式 Flush 的调用方（流式/SSE）不压缩，避免压缩缓冲改变推送时序。
	if !w.headerSent {
		_, _ = w.decide(false)
	}
	if w.compressed {
		_ = w.gz.Flush()
	}
	w.ResponseWriter.Flush()
}

func (w *gzipResponseWriter) Status() int { return w.status }

func (w *gzipResponseWriter) Size() int { return w.payload }

func (w *gzipResponseWriter) Written() bool { return w.headerSent || w.payload > 0 }

// compressible 判断当前响应是否值得压缩；判据在写头之前求值。
func (w *gzipResponseWriter) compressible() bool {
	if w.status < http.StatusOK || w.status == http.StatusNoContent ||
		w.status == http.StatusNotModified || w.status == http.StatusPartialContent {
		return false
	}
	if w.Header().Get("Content-Encoding") != "" || w.Header().Get("Content-Range") != "" {
		return false
	}
	ct := w.Header().Get("Content-Type")
	if ct == "" {
		if len(w.buf) == 0 {
			return false
		}
		ct = http.DetectContentType(w.buf)
	}
	return compressibleContentType(ct)
}

// decide 只执行一次：压缩则替换为 gzip 流，否则原样写出已缓冲内容。
func (w *gzipResponseWriter) decide(compress bool) (int, error) {
	if w.headerSent {
		return 0, nil
	}
	w.headerSent = true
	w.compressed = compress && w.compressible()
	w.ResponseWriter.WriteHeader(w.status)
	if w.compressed {
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Del("Content-Length")
		w.gz = gzip.NewWriter(w.ResponseWriter)
		if len(w.buf) > 0 {
			if _, err := w.gz.Write(w.buf); err != nil {
				return 0, err
			}
		}
		w.buf = nil
		return w.payload, nil
	}
	if len(w.buf) > 0 {
		if _, err := w.ResponseWriter.Write(w.buf); err != nil {
			return 0, err
		}
		w.buf = nil
	}
	return w.payload, nil
}

func (w *gzipResponseWriter) Close() error {
	if !w.headerSent {
		// 正常响应：达到阈值才压缩；暂未写任何内容则发送空响应头。
		_, _ = w.decide(w.payload > 0 && w.compressible() && len(w.buf) >= w.minSize)
	}
	if w.gz != nil {
		return w.gz.Close()
	}
	return nil
}

// ---------- 会话 ----------

func setSessionCookie(c *gin.Context, sid string, secure bool) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(sessCookie, sid, int((30 * 24 * time.Hour).Seconds()), "/", "", secure, true)
}

// requireSession 强制会话。无会话 → 401/40101，前端据此清态并引导登录。
func requireSession(sessions SessionStore) gin.HandlerFunc {
	return func(c *gin.Context) {
		sid, err := c.Cookie(sessCookie)
		if err != nil || sid == "" {
			failWith(c, http.StatusUnauthorized, CodeUnauthenticated, "登录状态已失效")
			c.Abort()
			return
		}
		uid, ok, err := sessions.Get(c.Request.Context(), sid)
		if err != nil {
			failWith(c, http.StatusInternalServerError, CodeInternal, "服务异常，请稍后重试")
			c.Abort()
			return
		}
		if !ok {
			failWith(c, http.StatusUnauthorized, CodeUnauthenticated, "登录状态已失效")
			c.Abort()
			return
		}
		c.Set(ctxUserID, uid)
		c.Next()
	}
}

func userID(c *gin.Context) int64 {
	v, _ := c.Get(ctxUserID)
	id, _ := v.(int64)
	return id
}

// ---------- 幂等 ----------

// requireIdempotencyKey 所有写接口必须带 Idempotency-Key（技术方案 4.0）。
// 这条约束是连抽模型下防「一次点击扣两张卡」的前提，缺失直接 400。
func requireIdempotencyKey() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.GetHeader("Idempotency-Key") == "" {
			failWith(c, http.StatusBadRequest, CodeInvalidParam, "缺少 Idempotency-Key")
			c.Abort()
			return
		}
		c.Next()
	}
}

// ---------- 限流 ----------

// rateLimiter 固定窗口计数器。技术方案 3.5：抽卡 60 次/分 + 25 次/10 秒
// （每日池 20 张后上调，保证连抽 20 次与抽空探测不会先撞 429）。
type rateLimiter struct {
	mu        sync.Mutex
	hits      map[string][]time.Time
	limit     int
	window    time.Duration
	allows    uint64
	lastSweep time.Time
}

func newRateLimiter(limit int, window time.Duration) *rateLimiter {
	return &rateLimiter{hits: make(map[string][]time.Time), limit: limit, window: window}
}

func (r *rateLimiter) allow(key string, now time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.allows++
	r.maybeSweepLocked(now)
	cut := now.Add(-r.window)
	kept := r.hits[key][:0]
	for _, t := range r.hits[key] {
		if t.After(cut) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= r.limit {
		r.hits[key] = kept
		return false
	}
	r.hits[key] = append(kept, now)
	return true
}

// maybeSweepLocked 惰性清理长期不再访问的 key：每 1024 次调用或超过一个窗口
// 清理一次，均摊成本很低，同时避免长时间运行后 hits 只增不减。
func (r *rateLimiter) maybeSweepLocked(now time.Time) {
	if r.allows%1024 != 0 && now.Sub(r.lastSweep) < r.window {
		return
	}
	r.sweepLocked(now)
}

// sweepLocked 删除窗口内已无命中的空桶，保留仍然活跃的 key（固定窗口语义不变）。
func (r *rateLimiter) sweepLocked(now time.Time) {
	cut := now.Add(-r.window)
	for key, times := range r.hits {
		kept := times[:0]
		for _, t := range times {
			if t.After(cut) {
				kept = append(kept, t)
			}
		}
		if len(kept) == 0 {
			delete(r.hits, key)
			continue
		}
		r.hits[key] = kept
	}
	r.lastSweep = now
}

func rateLimitMW(limiters ...*rateLimiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		key := c.ClientIP()
		if uid := userID(c); uid != 0 {
			key = itoa64(uid)
		}
		now := time.Now()
		for _, l := range limiters {
			if !l.allow(key, now) {
				c.Header("Retry-After", "10")
				failWith(c, http.StatusTooManyRequests, CodeRateLimited, "操作过于频繁")
				c.Abort()
				return
			}
		}
		c.Next()
	}
}

// ---------- CSRF（同源校验）----------

// 技术方案 3.5：写接口要求 Origin/Referer 同源。SameSite=Lax 已阻断跨站表单，这里是双保险。
func sameOriginMW(allowedOrigins []string) gin.HandlerFunc {
	allowAll := len(allowedOrigins) == 0
	allowed := make(map[string]bool, len(allowedOrigins))
	for _, o := range allowedOrigins {
		allowed[o] = true
	}
	return func(c *gin.Context) {
		if allowAll || c.Request.Method == http.MethodGet || c.Request.Method == http.MethodHead {
			c.Next()
			return
		}
		origin := c.GetHeader("Origin")
		if origin == "" {
			// BUG-3 修复：原先 Origin 为空时直接放行，等于不校验。
			// 非浏览器客户端无 Origin，用 Sec-Fetch-Site 兜底；两者都缺则判断为非法跨站。
			site := c.GetHeader("Sec-Fetch-Site")
			if site == "same-origin" || site == "none" {
				c.Next()
				return
			}
			failWith(c, http.StatusForbidden, CodeGuestForbidden, "跨域请求被拒绝")
			c.Abort()
			return
		}
		if !allowed[origin] {
			failWith(c, http.StatusForbidden, CodeGuestForbidden, "跨域请求被拒绝")
			c.Abort()
			return
		}
		c.Next()
	}
}

func itoa64(n int64) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
