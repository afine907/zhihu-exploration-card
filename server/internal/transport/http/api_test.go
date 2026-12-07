package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
	sqlitestore "github.com/afine907/zhihu-exploration-card/server/internal/store/sqlite"
)

type testEnv struct {
	srv  *httptest.Server
	repo *sqlitestore.Repo
	jar  []*http.Cookie
	// sessions 让测试能直接给「已绑定知乎」的用户建会话，
	// 从而验证与游客额度无关的既有契约（每日 10 张、抽空等）。
	sessions SessionStore
}

func newEnv(t *testing.T, bizDate string, poolSize int) *testEnv {
	t.Helper()
	repo, err := sqlitestore.NewInMemory()
	if err != nil {
		t.Fatal(err)
	}
	// 造池：approved -> scheduled(入池) -> published(日切)
	for i := 0; i < poolSize; i++ {
		no := int32(42 + i)
		id, err := repo.SeedCard(sqlitestore.SeedCard{
			CardNo: no, Status: domain.CardApproved, Grade: domain.GradeVerified,
			Title: "测试卡", Summary: "摘要", Discipline: "认知科学",
			ReadingMinutes: 3, Verifier: "知乎专业编辑部", SourceCount: 2,
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := repo.SeedPollBlock(id, 1); err != nil {
			t.Fatal(err)
		}
		if err := repo.PutPoolEntry(context.Background(), bizDate, int16(i+1), id, 1); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := repo.PublishPool(context.Background(), bizDate); err != nil {
		t.Fatal(err)
	}

	sessions := NewSessionStore()
	r := NewRouter(Deps{Repo: repo, FixedNow: bizDate + "T10:00:00+08:00", Sessions: sessions})
	srv := httptest.NewServer(r)
	t.Cleanup(func() { srv.Close(); _ = repo.Close() })
	return &testEnv{srv: srv, repo: repo, sessions: sessions}
}

func (e *testEnv) do(t *testing.T, method, path, body string, hdr map[string]string) (int, map[string]any) {
	t.Helper()
	var rdr *strings.Reader
	if body == "" {
		rdr = strings.NewReader("")
	} else {
		rdr = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, e.srv.URL+path, rdr)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", e.srv.URL)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	for _, c := range e.jar {
		req.AddCookie(c)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if cs := resp.Cookies(); len(cs) > 0 {
		e.jar = cs
	}
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func (e *testEnv) guestLogin(t *testing.T) {
	t.Helper()
	code, body := e.do(t, "POST", "/api/v1/auth/guest", `{"deviceId":"dev-http-1"}`, nil)
	if code != 200 {
		t.Fatalf("guest login failed: %d %v", code, body)
	}
}

// boundLogin 造一个已绑定知乎的正式账号并直接把会话塞进 Cookie jar。
// 游客额度只对 is_guest 生效，涉及每日 10 张 / 抽空的既有用例需要非游客身份。
func (e *testEnv) boundLogin(t *testing.T) {
	t.Helper()
	u, err := e.repo.CreateZhihuUser(context.Background(), "zhihu:http-bound-"+e.srv.URL, "已绑定的读者", "")
	if err != nil {
		t.Fatalf("create bound user: %v", err)
	}
	sid, err := e.sessions.Create(context.Background(), u.ID)
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	e.jar = append(e.jar, &http.Cookie{Name: sessCookie, Value: sid})
}

func data(body map[string]any) map[string]any {
	d, _ := body["data"].(map[string]any)
	return d
}

func num(m map[string]any, k string) float64 {
	v, _ := m[k].(float64)
	return v
}

// 无会话访问 /today → 401 + 业务码 40101。
func TestTodayRequiresSession(t *testing.T) {
	e := newEnv(t, "2026-12-04", 3)
	code, body := e.do(t, "GET", "/api/v1/today", "", nil)
	if code != http.StatusUnauthorized {
		t.Fatalf("want 401, got %d (%v)", code, body)
	}
	if num(body, "code") != 40101 {
		t.Fatalf("want code 40101, got %v", body["code"])
	}
}

// 游客会话 → fresh 态，不泄露卡号。
func TestGuestLoginThenFreshToday(t *testing.T) {
	e := newEnv(t, "2026-12-04", 3)
	e.guestLogin(t)

	code, body := e.do(t, "GET", "/api/v1/today", "", nil)
	if code != 200 {
		t.Fatalf("want 200, got %d (%v)", code, body)
	}
	d := data(body)
	if d["drawState"] != "fresh" {
		t.Fatalf("want fresh, got %v", d["drawState"])
	}
	if num(d, "poolSize") != 3 || num(d, "remaining") != 3 {
		t.Fatalf("want pool 3 remaining 3, got %v/%v", d["poolSize"], d["remaining"])
	}
	// dailyLimit / availableCount 是前端算「今日最多抽 10 张」与剩余额的契约字段，不能漏。
	if num(d, "dailyLimit") != 10 || num(d, "availableCount") != 3 {
		t.Fatalf("want dailyLimit 10 availableCount 3, got %v/%v", d["dailyLimit"], d["availableCount"])
	}
	back, _ := d["cardBack"].(map[string]any)
	if back["cardNoLabel"] != "NO. ???" {
		t.Fatalf("cardBack leaked card no: %v", back["cardNoLabel"])
	}
	cards, _ := d["drawnCards"].([]any)
	if len(cards) != 0 {
		t.Fatalf("fresh must have empty drawnCards, got %d", len(cards))
	}
}

// 游客免费额度：抽 3 张后第 4 张给 403/40304（引导登录），remaining 同步收敛。
func TestGuestDrawGateOverHTTP(t *testing.T) {
	e := newEnv(t, "2026-12-04", 5)
	e.guestLogin(t)

	seen := map[float64]bool{}
	for i := 1; i <= domain.GuestDrawLimit; i++ {
		code, body := e.do(t, "POST", "/api/v1/today/draw", `{"client":"h5"}`,
			map[string]string{"Idempotency-Key": "k" + itoa(i)})
		if code != 200 {
			t.Fatalf("draw %d: want 200, got %d (%v)", i, code, body)
		}
		d := data(body)
		jd, _ := d["justDrawn"].(map[string]any)
		if jd == nil {
			t.Fatalf("draw %d: justDrawn missing", i)
		}
		no := num(jd, "cardNo")
		if seen[no] {
			t.Fatalf("draw %d: duplicate cardNo %v", i, no)
		}
		seen[no] = true
		if num(d, "remaining") != float64(domain.GuestDrawLimit-i) {
			t.Fatalf("draw %d: want remaining %d, got %v", i, domain.GuestDrawLimit-i, d["remaining"])
		}
		if num(d, "guestDrawLimit") != float64(domain.GuestDrawLimit) {
			t.Fatalf("draw %d: guestDrawLimit missing/incorrect: %v", i, d["guestDrawLimit"])
		}
	}

	code, body := e.do(t, "POST", "/api/v1/today/draw", `{"client":"h5"}`,
		map[string]string{"Idempotency-Key": "k-over"})
	if code != http.StatusForbidden {
		t.Fatalf("want 403 after guest quota, got %d (%v)", code, body)
	}
	if num(body, "code") != 40304 {
		t.Fatalf("want code 40304, got %v", body["code"])
	}
	// 览图必须自述「该登录了」，前端才能切引导形态而不是「已抽完」。
	_, view := e.do(t, "GET", "/api/v1/today", "", nil)
	if got := data(view)["reason"]; got != "login_required" {
		t.Fatalf("view reason=%v, want login_required", got)
	}
}

// 幂等：同 key 重放不多扣卡，且标记 idempotentReplay。
func TestDrawIdempotencyOverHTTP(t *testing.T) {
	e := newEnv(t, "2026-12-04", 3)
	e.guestLogin(t)
	hdr := map[string]string{"Idempotency-Key": "same-key"}

	_, b1 := e.do(t, "POST", "/api/v1/today/draw", `{"client":"h5"}`, hdr)
	_, b2 := e.do(t, "POST", "/api/v1/today/draw", `{"client":"h5"}`, hdr)
	d1, d2 := data(b1), data(b2)

	if num(d1, "drawnCount") != 1 || num(d2, "drawnCount") != 1 {
		t.Fatalf("replay consumed extra card: %v -> %v", d1["drawnCount"], d2["drawnCount"])
	}
	if d2["idempotentReplay"] != true {
		t.Fatalf("want idempotentReplay=true, got %v", d2["idempotentReplay"])
	}
}

// 缺少 Idempotency-Key 的写请求被拒（技术方案 4.0）。
func TestDrawRequiresIdempotencyKey(t *testing.T) {
	e := newEnv(t, "2026-12-04", 3)
	e.guestLogin(t)
	code, body := e.do(t, "POST", "/api/v1/today/draw", `{"client":"h5"}`, nil)
	if code != http.StatusBadRequest || num(body, "code") != 40001 {
		t.Fatalf("want 400/40001 without Idempotency-Key, got %d %v", code, body)
	}
}

// 越权：枚举当日池内未抽到的卡 → 403/40302。
func TestReadUndrawnPoolCardForbidden(t *testing.T) {
	e := newEnv(t, "2026-12-04", 3)
	e.guestLogin(t)

	code, body := e.do(t, "GET", "/api/v1/cards/44", "", nil)
	if code != http.StatusForbidden || num(body, "code") != 40302 {
		t.Fatalf("want 403/40302 for undrawn pool card, got %d %v", code, body)
	}
}

// 抽到后即可读正文，且 blocks 可用。
func TestReadDrawnCard(t *testing.T) {
	e := newEnv(t, "2026-12-04", 3)
	e.guestLogin(t)
	_, b := e.do(t, "POST", "/api/v1/today/draw", `{"client":"h5"}`,
		map[string]string{"Idempotency-Key": "k1"})
	jd, _ := data(b)["justDrawn"].(map[string]any)
	no := int(num(jd, "cardNo"))

	code, body := e.do(t, "GET", "/api/v1/cards/"+itoa(no), "", nil)
	if code != 200 {
		t.Fatalf("want 200, got %d (%v)", code, body)
	}
	d := data(body)
	if d["title"] == "" {
		t.Fatal("title missing")
	}
	blocks, _ := d["blocks"].([]any)
	if len(blocks) == 0 {
		t.Fatal("blocks missing")
	}
}

// 游客收藏 → 403/40301（功能受限但不跳转）。
func TestGuestCollectForbidden(t *testing.T) {
	e := newEnv(t, "2026-12-04", 3)
	e.guestLogin(t)
	_, b := e.do(t, "POST", "/api/v1/today/draw", `{"client":"h5"}`,
		map[string]string{"Idempotency-Key": "k1"})
	jd, _ := data(b)["justDrawn"].(map[string]any)
	no := int(num(jd, "cardNo"))

	code, body := e.do(t, "POST", "/api/v1/cards/"+itoa(no)+"/collect", "{}",
		map[string]string{"Idempotency-Key": "c1"})
	if code != http.StatusForbidden || num(body, "code") != 40301 {
		t.Fatalf("want 403/40301, got %d %v", code, body)
	}
}

// 投票：合法 → 200；非法选项 → 400/40001。
func TestPollOverHTTP(t *testing.T) {
	e := newEnv(t, "2026-12-04", 3)
	e.guestLogin(t)
	_, b := e.do(t, "POST", "/api/v1/today/draw", `{"client":"h5"}`,
		map[string]string{"Idempotency-Key": "k1"})
	jd, _ := data(b)["justDrawn"].(map[string]any)
	no := int(num(jd, "cardNo"))

	_, detail := e.do(t, "GET", "/api/v1/cards/"+itoa(no), "", nil)
	blocks, _ := data(detail)["blocks"].([]any)
	blk, _ := blocks[0].(map[string]any)
	blockID := int(num(blk, "id"))

	code, body := e.do(t, "POST", "/api/v1/cards/"+itoa(no)+"/poll",
		`{"blockId":`+itoa(blockID)+`,"optionKey":"optimal"}`,
		map[string]string{"Idempotency-Key": "v1"})
	if code != 200 {
		t.Fatalf("want 200, got %d (%v)", code, body)
	}
	if data(body)["userVote"] != "optimal" {
		t.Fatalf("want userVote=optimal, got %v", data(body)["userVote"])
	}

	code, body = e.do(t, "POST", "/api/v1/cards/"+itoa(no)+"/poll",
		`{"blockId":`+itoa(blockID)+`,"optionKey":"bogus"}`,
		map[string]string{"Idempotency-Key": "v2"})
	if code != http.StatusBadRequest || num(body, "code") != 40001 {
		t.Fatalf("want 400/40001 for bogus option, got %d %v", code, body)
	}
}

// 卡片库：返回已发布卡 + 分级 facets。
func TestLibraryList(t *testing.T) {
	e := newEnv(t, "2026-12-04", 3)
	e.guestLogin(t)
	code, body := e.do(t, "GET", "/api/v1/cards?limit=10", "", nil)
	if code != 200 {
		t.Fatalf("want 200, got %d (%v)", code, body)
	}
	d := data(body)
	items, _ := d["items"].([]any)
	if len(items) != 3 {
		t.Fatalf("want 3 published cards, got %d", len(items))
	}
	if _, ok := d["gradeFacets"].(map[string]any); !ok {
		t.Fatal("gradeFacets missing")
	}
}

// 轨迹：抽卡与进度反映到统计。
func TestTrajectory(t *testing.T) {
	e := newEnv(t, "2026-12-04", 3)
	e.guestLogin(t)
	_, b := e.do(t, "POST", "/api/v1/today/draw", `{"client":"h5"}`,
		map[string]string{"Idempotency-Key": "k1"})
	jd, _ := data(b)["justDrawn"].(map[string]any)
	no := int(num(jd, "cardNo"))
	e.do(t, "POST", "/api/v1/cards/"+itoa(no)+"/read", "{}", map[string]string{"Idempotency-Key": "read"})
	e.do(t, "PUT", "/api/v1/cards/"+itoa(no)+"/progress", `{"maxPct":100,"dwellMs":9000}`,
		map[string]string{"Idempotency-Key": "p1"})

	code, body := e.do(t, "GET", "/api/v1/trajectory", "", nil)
	if code != 200 {
		t.Fatalf("want 200, got %d (%v)", code, body)
	}
	stats, _ := data(body)["stats"].(map[string]any)
	if num(stats, "cardsRead") != 1 {
		t.Fatalf("want cardsRead=1, got %v", stats["cardsRead"])
	}
	if num(stats, "disciplines") != 1 {
		t.Fatalf("want disciplines=1, got %v", stats["disciplines"])
	}
	tl, _ := data(body)["timeline"].([]any)
	if len(tl) != 1 {
		t.Fatalf("want 1 timeline entry, got %d", len(tl))
	}
}

// 未编排日 → not_ready，且不报错。
func TestTodayNotReady(t *testing.T) {
	e := newEnv(t, "2026-12-04", 0)
	e.guestLogin(t)
	code, body := e.do(t, "GET", "/api/v1/today", "", nil)
	if code != 200 {
		t.Fatalf("want 200, got %d (%v)", code, body)
	}
	if data(body)["drawState"] != "not_ready" {
		t.Fatalf("want not_ready, got %v", data(body)["drawState"])
	}
}

// 健康检查。
func TestHealthz(t *testing.T) {
	e := newEnv(t, "2026-12-04", 1)
	code, _ := e.do(t, "GET", "/healthz", "", nil)
	if code != 200 {
		t.Fatalf("want 200, got %d", code)
	}
}

func itoa(n int) string {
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

// BUG-2 回归：抽满池后立即再抽，必须拿到 409/40904（切抽空态），
// 不能被限流拦成 429 —— 否则前端无法区分「抽完了」和「被限流了」。
func TestDrawExhaustedBeatsRateLimit(t *testing.T) {
	e := newEnv(t, "2026-12-04", 5)
	e.boundLogin(t)

	for i := 1; i <= 5; i++ {
		code, body := e.do(t, "POST", "/api/v1/today/draw", `{"client":"h5"}`,
			map[string]string{"Idempotency-Key": "burst-" + itoa(i)})
		if code != 200 {
			t.Fatalf("draw %d failed: %d %v", i, code, body)
		}
	}
	// 紧接着第 6 次（同一 10 秒窗口内）
	code, body := e.do(t, "POST", "/api/v1/today/draw", `{"client":"h5"}`,
		map[string]string{"Idempotency-Key": "burst-6"})
	if code == http.StatusTooManyRequests {
		t.Fatalf("rate limit shadowed exhaustion: got 429 instead of 40904")
	}
	if code != http.StatusConflict || num(body, "code") != 40904 {
		t.Fatalf("want 409/40904, got %d %v", code, body)
	}
}

// 每日 20 张：连抽 20 次不能被 10 秒突发限流截断，第 21 次必须拿到 40904。
func TestDrawTenThenExhaustedBeatsRateLimit(t *testing.T) {
	e := newEnv(t, "2026-12-04", 20)
	e.boundLogin(t)

	for i := 1; i <= 10; i++ {
		code, body := e.do(t, "POST", "/api/v1/today/draw", `{"client":"h5"}`,
			map[string]string{"Idempotency-Key": "pool20-" + itoa(i)})
		if code != 200 {
			t.Fatalf("draw #%d failed: %d %v", i, code, body)
		}
	}
	code, body := e.do(t, "POST", "/api/v1/today/draw", `{"client":"h5"}`,
		map[string]string{"Idempotency-Key": "pool20-over"})
	if code == http.StatusTooManyRequests {
		t.Fatalf("rate limit shadowed exhaustion after 20 draws: 429 %v", body)
	}
	if code != http.StatusConflict || num(body, "code") != 40905 {
		t.Fatalf("want 409/40905 on 11th draw, got %d %v", code, body)
	}
}

// BUG-3 回归：启用同源限制后，跨站 Origin 的写请求必须被拒。
// 原来的实现「Origin 为空则放行」，等于该校验形同虚设。
func TestCrossOriginWriteRejected(t *testing.T) {
	repo, err := sqlitestore.NewInMemory()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	r := NewRouter(Deps{
		Repo: repo, FixedNow: "2026-12-04T10:00:00+08:00",
		AllowedOrigins: []string{"https://ec.example.com"},
	})
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)

	req, _ := http.NewRequest("POST", srv.URL+"/api/v1/auth/guest", strings.NewReader(`{"deviceId":"x"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://evil.example.com")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-origin write must be 403, got %d", resp.StatusCode)
	}

	// 同源放行
	req2, _ := http.NewRequest("POST", srv.URL+"/api/v1/auth/guest", strings.NewReader(`{"deviceId":"y"}`))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("Origin", "https://ec.example.com")
	resp2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("same-origin write should pass, got %d", resp2.StatusCode)
	}
}

// BUG-4 回归：未登录时会话探测必须返回 200 + authed=false，
// 不能返回 401 —— 否则前端控制台把「正常未登录」渲染成网络错误。
func TestSessionProbeNeverReturns401(t *testing.T) {
	e := newEnv(t, "2026-12-04", 1)

	code, body := e.do(t, "GET", "/api/v1/auth/session", "", nil)
	if code != 200 {
		t.Fatalf("anon probe must be 200, got %d", code)
	}
	if data(body)["authed"] != false {
		t.Fatalf("want authed=false, got %v", data(body)["authed"])
	}

	e.guestLogin(t)
	code, body = e.do(t, "GET", "/api/v1/auth/session", "", nil)
	if code != 200 || data(body)["authed"] != true {
		t.Fatalf("authed probe wrong: %d %v", code, body)
	}
	if _, hasMe := data(body)["me"]; !hasMe {
		t.Fatal("authed probe should include me payload")
	}
}
