// Command loadgen 是性能 A/B 用的压测器（标准库实现，无第三方依赖）。
//
// 为什么自己写：本机没有 oha/k6/wrk，也不希望为了压测去联网装工具。
// 需求本身很简单——多 VU 并发跑真实用户旅程，按端点统计延迟分位数，
// 输出 JSON 供 scripts/perf_ab.sh 对照 A/B。
//
// 用法：
//
//	go run ./cmd/loadgen -base http://127.0.0.1:8791 -vus 50 -duration 30s -out perf/out/a.json
//
// 旅程设计（贴近真实使用）：
//  1. 每个 VU 用独立 deviceId 建访客会话（避开按用户分桶的限流）
//  2. 抽满当日 20 张（每次带新的 Idempotency-Key）
//  3. 一直重复「今日页 + 轨迹 + 读卡」直到时长结束或请求数用尽
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/http/cookiejar"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

type sample struct {
	Endpoint string  `json:"endpoint"`
	Millis   float64 `json:"-"`
	Bytes    int64   `json:"-"`
	Err      string  `json:"-"`
}

type endpointStat struct {
	Endpoint    string         `json:"endpoint"`
	Count       int            `json:"count"`
	Errors      int            `json:"errors"`
	ErrorByCode map[string]int `json:"errorByCode,omitempty"`
	P50Ms       float64        `json:"p50Ms"`
	P90Ms       float64        `json:"p90Ms"`
	P95Ms       float64        `json:"p95Ms"`
	P99Ms       float64        `json:"p99Ms"`
	MaxMs       float64        `json:"maxMs"`
	AvgBytes    float64        `json:"avgBytes"`
}

type report struct {
	Base        string         `json:"base"`
	VUs         int            `json:"vus"`
	DurationS   float64        `json:"durationSeconds"`
	StartedAt   string         `json:"startedAt"`
	TotalOps    int            `json:"totalOps"`
	TotalRPS    float64        `json:"rps"`
	TotalErrors int            `json:"totalErrors"`
	Endpoints   []endpointStat `json:"endpoints"`
}

func main() {
	base := flag.String("base", "http://127.0.0.1:8787", "目标服务地址")
	vus := flag.Int("vus", 20, "并发虚拟用户数")
	duration := flag.Duration("duration", 20*time.Second, "压测时长")
	warmup := flag.Duration("warmup", 3*time.Second, "预热时长（不计入统计）")
	out := flag.String("out", "", "结果 JSON 输出路径（空则打印到 stdout）")
	draws := flag.Int("draws", 3, "每个 VU 抽几张（<=0 表示不抽；游客免费额度是 3 张）")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), *duration+*warmup+30*time.Second)
	defer cancel()

	// 预热：跑一小段，把连接、预编译语句、JIT 类的东西先热起来
	warmCtx, warmCancel := context.WithTimeout(ctx, *warmup)
	run(warmCtx, *base, max(1, *vus/4), *draws, false)
	warmCancel()

	start := time.Now()
	runCtx, runCancel := context.WithTimeout(ctx, *duration)
	collected := run(runCtx, *base, *vus, *draws, true)
	runCancel()
	elapsed := time.Since(start).Seconds()

	rep := report{
		Base:      *base,
		VUs:       *vus,
		DurationS: round2(elapsed),
		StartedAt: start.Format(time.RFC3339),
		Endpoints: summarize(collected),
	}
	for _, e := range rep.Endpoints {
		rep.TotalOps += e.Count
		rep.TotalErrors += e.Errors
	}
	rep.TotalRPS = round2(float64(rep.TotalOps) / elapsed)

	b, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		fmt.Fprintln(os.Stderr, "marshal:", err)
		os.Exit(1)
	}
	if *out == "" {
		fmt.Println(string(b))
		return
	}
	if err := os.MkdirAll(dirOf(*out), 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "mkdir:", err)
		os.Exit(1)
	}
	if err := os.WriteFile(*out, b, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "write:", err)
		os.Exit(1)
	}
	fmt.Printf("loadgen: %s  %d ops  %.1f rps  errors=%d  -> %s\n",
		*base, rep.TotalOps, rep.TotalRPS, rep.TotalErrors, *out)
}

// run 起 N 个 VU 跑完整旅程，返回采集到的样本。
func run(ctx context.Context, base string, vus, draws int, record bool) []sample {
	var (
		mu      sync.Mutex
		samples []sample
		wg      sync.WaitGroup
	)
	emit := func(s sample) {
		if !record {
			return
		}
		mu.Lock()
		samples = append(samples, s)
		mu.Unlock()
	}

	for i := 0; i < vus; i++ {
		wg.Add(1)
		go func(vu int) {
			defer wg.Done()
			v := &visitor{
				base:   strings.TrimRight(base, "/"),
				device: fmt.Sprintf("loadgen-%d-%d", time.Now().UnixNano(), vu),
				emit:   emit,
			}
			v.run(ctx, draws)
		}(i)
	}
	wg.Wait()
	return samples
}

type visitor struct {
	base   string
	device string
	client *http.Client
	emit   func(sample)

	cardNos []int32
	// cookie 手动保存会话 Cookie。
	// 服务端默认 COOKIE_SECURE=true，而 Go 的 cookiejar 不会把 Secure Cookie
	// 发到 http:// 上，压测会全部 401；这里直接回放 Set-Cookie 的 name=value。
	cookie string
}

func (v *visitor) httpClient() *http.Client {
	if v.client != nil {
		return v.client
	}
	jar, _ := cookiejar.New(nil)
	v.client = &http.Client{
		Jar:     jar,
		Timeout: 30 * time.Second,
		Transport: &http.Transport{
			MaxIdleConns:        8,
			MaxIdleConnsPerHost: 8,
			IdleConnTimeout:     90 * time.Second,
		},
	}
	return v.client
}

func (v *visitor) run(ctx context.Context, draws int) {
	if !v.call(ctx, "auth/guest", http.MethodPost, "/api/v1/auth/guest",
		map[string]string{"Content-Type": "application/json"},
		[]byte(`{"deviceId":"`+v.device+`","nickname":"压测访客"}`)) {
		return
	}

	// 抽满当日卡（每次一个独立幂等键）
	for key := 0; key < draws; key++ {
		hdr := map[string]string{
			"Content-Type":    "application/json",
			"Idempotency-Key": fmt.Sprintf("%s-%d", v.device, key),
		}
		body, code := v.callBody(ctx, "today/draw", http.MethodPost, "/api/v1/today/draw", hdr, []byte(`{"client":"h5"}`))
		if code == -1 || code == 0 || code == http.StatusUnauthorized {
			return
		}
		if code == http.StatusConflict || code == http.StatusForbidden {
			break // 池抽空了 / 游客免费额度用完（40304），都不该算作失败
		}
		v.collectCardNos(body)
	}

	// 读流量：今日页 + 轨迹 + 随机读卡，跑满时长
	for ctx.Err() == nil {
		if _, code := v.callBody(ctx, "today", http.MethodGet, "/api/v1/today", nil, nil); code == 0 || code == http.StatusUnauthorized {
			return
		}
		if _, code := v.callBody(ctx, "trajectory", http.MethodGet, "/api/v1/trajectory?limit=20", nil, nil); code == 0 || code == http.StatusUnauthorized {
			return
		}
		if len(v.cardNos) > 0 {
			no := v.cardNos[rand.Intn(len(v.cardNos))]
			if _, code := v.callBody(ctx, "card", http.MethodGet, fmt.Sprintf("/api/v1/cards/%d", no), nil, nil); code == 0 || code == http.StatusUnauthorized {
				return
			}
		}
	}
}

func (v *visitor) collectCardNos(body []byte) {
	var payload struct {
		Data struct {
			DrawnCards []struct {
				CardNo int32 `json:"cardNo"`
			} `json:"drawnCards"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return
	}
	v.cardNos = v.cardNos[:0]
	for _, c := range payload.Data.DrawnCards {
		v.cardNos = append(v.cardNos, c.CardNo)
	}
}

func (v *visitor) call(ctx context.Context, label, method, path string, headers map[string]string, body []byte) bool {
	_, code := v.callBody(ctx, label, method, path, headers, body)
	return code != 0
}

func (v *visitor) callBody(ctx context.Context, label, method, path string, headers map[string]string, body []byte) ([]byte, int) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, v.base+path, reader)
	if err != nil {
		v.emit(sample{Endpoint: label, Err: err.Error()})
		return nil, 0
	}
	for k, val := range headers {
		req.Header.Set(k, val)
	}
	if v.cookie != "" {
		req.Header.Set("Cookie", v.cookie)
	}

	start := time.Now()
	resp, err := v.httpClient().Do(req)
	took := float64(time.Since(start).Microseconds()) / 1000
	if err != nil {
		// 上下文取消不是错误，是压测结束
		if ctx.Err() != nil {
			return nil, -1
		}
		v.emit(sample{Endpoint: label, Millis: took, Err: "network"})
		return nil, 0
	}
	defer resp.Body.Close()
	if ck := resp.Header.Get("Set-Cookie"); ck != "" {
		if i := strings.Index(ck, ";"); i > 0 {
			v.cookie = ck[:i]
		} else {
			v.cookie = ck
		}
	}
	respBody, _ := io.ReadAll(resp.Body)

	s := sample{Endpoint: label, Millis: took, Bytes: int64(len(respBody))}
	if resp.StatusCode >= 400 {
		s.Err = fmt.Sprintf("%d", resp.StatusCode)
	}
	v.emit(s)
	return respBody, resp.StatusCode
}

func summarize(samples []sample) []endpointStat {
	group := map[string][]sample{}
	for _, s := range samples {
		group[s.Endpoint] = append(group[s.Endpoint], s)
	}
	var out []endpointStat
	for name, list := range group {
		lat := make([]float64, 0, len(list))
		stat := endpointStat{Endpoint: name, ErrorByCode: map[string]int{}}
		var bytesTotal int64
		for _, s := range list {
			lat = append(lat, s.Millis)
			bytesTotal += s.Bytes
			if s.Err != "" {
				stat.Errors++
				stat.ErrorByCode[s.Err]++
			}
		}
		sort.Float64s(lat)
		stat.Count = len(lat)
		stat.P50Ms = round2(percentile(lat, 0.50))
		stat.P90Ms = round2(percentile(lat, 0.90))
		stat.P95Ms = round2(percentile(lat, 0.95))
		stat.P99Ms = round2(percentile(lat, 0.99))
		stat.MaxMs = round2(lat[len(lat)-1])
		if len(lat) > 0 {
			stat.AvgBytes = round2(float64(bytesTotal) / float64(len(lat)))
		}
		if len(stat.ErrorByCode) == 0 {
			stat.ErrorByCode = nil
		}
		out = append(out, stat)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Endpoint < out[j].Endpoint })
	return out
}

func percentile(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	idx := int(p * float64(len(sorted)))
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return sorted[idx]
}

func round2(f float64) float64 { return float64(int(f*100+0.5)) / 100 }

func dirOf(path string) string {
	if i := strings.LastIndexAny(path, `/\`); i > 0 {
		return path[:i]
	}
	return "."
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
