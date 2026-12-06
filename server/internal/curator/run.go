package curator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/afine907/zhihu-exploration-card/server/internal/store"
)

// Runner 编排一次完整生产：采集 → 计划 → 写作 → QC → 入库 → 编排 → 发布。
type Runner struct {
	Cfg    Config
	Store  store.CuratorStore
	Source Source
	Gen    Generator
	Now    func() time.Time
	Logf   func(format string, args ...any)
}

func (r *Runner) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

func (r *Runner) logf(format string, args ...any) {
	if r.Logf != nil {
		r.Logf(format, args...)
	}
}

type drafted struct {
	topic  topic
	draft  cardDraft
	hash   string
	issues []string
	failed bool
}

// Run 执行一次生产。返回值 error 只代表基础设施级失败；
// 内容不足等业务降级通过 Result.Status=degraded 表达。
func (r *Runner) Run(ctx context.Context) (*Result, error) {
	start := r.now()
	r.Cfg.ResolveTarget(start)
	target := r.Cfg.TargetAt()
	res := &Result{BizDate: r.Cfg.TargetDate, Target: r.Cfg.PoolTarget}

	if deadline := r.Cfg.DeadlineTime(); !deadline.IsZero() && r.Cfg.DryRun == false {
		// context 截止时刻按真实时钟计时，而 start 在测试里可能被固定到过去。
		// 若绝对截止时刻已经早于真实时间，WithDeadline 会生成一个立即取消的 context，
		// 整轮 run 刚开局就 deadline exceeded（固定日期用例在截止时刻之后必然复现）。
		// 生产里 start 就是真实时间，多这一个真实时钟判断不影响原有语义。
		if !deadline.After(start) || !deadline.After(time.Now()) {
			r.logf("deadline %s already passed; reuse existing pool if any", deadline.Format(time.RFC3339))
		} else {
			var cancel context.CancelFunc
			ctx, cancel = context.WithDeadline(ctx, deadline)
			defer cancel()
		}
	}

	if r.Cfg.DryRun {
		return r.dryRun(ctx, res, start)
	}

	if run, err := r.Store.GetRun(ctx, r.Cfg.TargetDate); err != nil {
		return nil, err
	} else if run != nil && run.Status == store.RunOK {
		res.Status = "skipped"
		res.Stage = run.Stage
		res.DurationMs = time.Since(start).Milliseconds()
		r.logf("run for %s already succeeded; skip", r.Cfg.TargetDate)
		return res, nil
	}

	release, ok, err := r.Store.TryLock(ctx, "curator:"+r.Cfg.TargetDate)
	if err != nil {
		return nil, err
	}
	if !ok {
		res.Status = "skipped"
		res.Stage = "locked"
		r.logf("another curator run holds the lock for %s", r.Cfg.TargetDate)
		return res, nil
	}
	defer release()

	runID, err := r.Store.StartRun(ctx, r.Cfg.TargetDate, r.Cfg.PoolTarget)
	if err != nil {
		return nil, err
	}
	finish := func(status, stage, errMsg string) {
		if ferr := r.Store.FinishRun(context.Background(), runID, status, stage, errMsg, store.RunCounts{
			Target: res.Target, Produced: res.Produced, Passed: res.Passed,
			Pooled: res.Pooled, Recycled: res.Recycled, QuotaUsed: res.QuotaCalls,
		}); ferr != nil {
			r.logf("finish run: %v", ferr)
		}
	}

	res.Stage = "collect"
	var topics []topic
	if r.Cfg.EvidencePath != "" {
		loaded, lerr := LoadEvidence(r.Cfg.EvidencePath)
		if lerr != nil {
			finish(store.RunFailed, "collect", lerr.Error())
			return res, fmt.Errorf("load evidence: %w", lerr)
		}
		topics = loaded
		if perr := r.persistEvidence(ctx, runID, topics); perr != nil {
			finish(store.RunFailed, "collect", perr.Error())
			return res, fmt.Errorf("persist evidence: %w", perr)
		}
	} else {
		var calls int
		var cerr error
		topics, calls, cerr = r.collect(ctx, runID)
		res.QuotaCalls = calls
		if cerr != nil {
			finish(store.RunFailed, "collect", cerr.Error())
			return res, fmt.Errorf("collect: %w", cerr)
		}
	}
	res.Topics = len(topics)
	r.logf("collected %d topics (%d api calls)", len(topics), res.QuotaCalls)
	if len(topics) == 0 {
		finish(store.RunFailed, "collect", "no topics")
		res.Status = store.RunFailed
		return res, errors.New("no topics collected")
	}

	res.Stage = "write"
	drafts := r.writeAll(ctx, topics)
	res.Produced = len(drafts)
	passed := make([]drafted, 0, len(drafts))
	seen := map[string]bool{}
	for _, d := range drafts {
		if d.failed || len(d.issues) > 0 {
			continue
		}
		if seen[d.hash] {
			continue
		}
		seen[d.hash] = true
		passed = append(passed, d)
	}
	res.Passed = len(passed)
	r.logf("drafted=%d passed=%d", res.Produced, res.Passed)

	if len(passed) < r.Cfg.PoolMin {
		finish(store.RunDegraded, "write", fmt.Sprintf("only %d cards passed QC", len(passed)))
		res.Status = store.RunDegraded
		res.DurationMs = time.Since(start).Milliseconds()
		return res, nil
	}

	res.Stage = "ingest"
	cardIDs := make([]int64, 0, len(passed))
	for _, d := range passed {
		if len(cardIDs) >= r.Cfg.PoolTarget {
			break
		}
		card := toGenCard(&d.draft, evidenceMap(d.topic.Evidence), runID, target)
		id, err := r.Store.InsertGeneratedCard(ctx, card)
		if err != nil {
			if errors.Is(err, store.ErrDuplicateContent) {
				r.logf("skip duplicate content: %s", d.draft.Title)
				continue
			}
			finish(store.RunFailed, "ingest", err.Error())
			return res, fmt.Errorf("insert card: %w", err)
		}
		cardIDs = append(cardIDs, id)
	}
	// 重跑接续：上次跑到 ingest 后失败时，已入库的卡要一起参与编排。
	if recovered, rerr := r.Store.RunCardIDs(ctx, runID); rerr == nil && len(recovered) > 0 {
		seen := map[int64]bool{}
		for _, id := range cardIDs {
			seen[id] = true
		}
		for _, id := range recovered {
			if !seen[id] {
				cardIDs = append(cardIDs, id)
			}
		}
	}

	res.Stage = "pool"
	// 预置卡（priority=0）先进池，其余名额交给本次 Agent 新鲜卡。
	presets, perr := r.Store.PresetCandidateIDs(ctx, r.Cfg.PresetLimit)
	if perr != nil {
		r.logf("preset candidates: %v", perr)
	}
	if len(presets) > r.Cfg.PoolTarget {
		presets = presets[:r.Cfg.PoolTarget]
	}
	freshSlots := r.Cfg.PoolTarget - len(presets)
	if freshSlots < 0 {
		freshSlots = 0
	}
	fresh := cardIDs
	if len(fresh) > freshSlots {
		fresh = fresh[:freshSlots]
	}
	poolIDs := append([]int64(nil), presets...)
	poolIDs = append(poolIDs, fresh...)
	recycled := 0
	if len(poolIDs) < r.Cfg.PoolTarget && r.Cfg.RecycleMax > 0 {
		need := r.Cfg.PoolTarget - len(poolIDs)
		if need > r.Cfg.RecycleMax {
			need = r.Cfg.RecycleMax
		}
		if ids, rerr := r.Store.RecycleCandidateIDs(ctx, target, r.Cfg.CooldownDays, need); rerr == nil {
			existing := map[int64]bool{}
			for _, id := range poolIDs {
				existing[id] = true
			}
			for _, id := range ids {
				if !existing[id] && len(poolIDs) < r.Cfg.PoolTarget {
					poolIDs = append(poolIDs, id)
					recycled++
				}
			}
		}
	}
	res.Recycled = recycled
	if len(poolIDs) < r.Cfg.PoolMin {
		finish(store.RunDegraded, "pool", "not enough cards for pool")
		res.Status = store.RunDegraded
		res.DurationMs = time.Since(start).Milliseconds()
		return res, nil
	}
	if _, perr := r.Store.ReplaceDailyPool(ctx, r.Cfg.TargetDate, fresh, poolIDs, r.Cfg.Force); perr != nil {
		if errors.Is(perr, store.ErrPoolExists) {
			r.logf("pool for %s already exists; keep it", r.Cfg.TargetDate)
			if existing, _ := r.Store.PoolCardIDs(ctx, r.Cfg.TargetDate); len(existing) > 0 {
				res.Pooled = len(existing)
			}
		} else {
			finish(store.RunFailed, "pool", perr.Error())
			return res, fmt.Errorf("replace pool: %w", perr)
		}
	} else {
		res.Pooled = len(poolIDs)
	}

	res.Stage = "publish"
	if _, perr := r.Store.PublishPoolAt(ctx, r.Cfg.TargetDate, target); perr != nil {
		finish(store.RunFailed, "publish", perr.Error())
		return res, fmt.Errorf("publish pool: %w", perr)
	}
	res.ReviewSample = sampleIDs(poolIDs, r.Cfg.Sample)
	if len(res.ReviewSample) > 0 {
		r.writeReview(res)
	}

	finish(store.RunOK, "done", "")
	res.Status = store.RunOK
	res.Stage = "done"
	res.DurationMs = time.Since(start).Milliseconds()
	return res, nil
}

// ExportEvidence 供 curator collect 使用：只采集并写文件，不落库。
func (r *Runner) ExportEvidence(ctx context.Context) (int, int, error) {
	topics, calls, err := r.gather(ctx)
	if err != nil {
		return 0, calls, err
	}
	if err := WriteEvidence(r.Cfg.OutPath, r.Cfg.TargetDate, topics); err != nil {
		return 0, calls, err
	}
	return len(topics), calls, nil
}

func (r *Runner) writeAll(ctx context.Context, topics []topic) []drafted {
	out := make([]drafted, len(topics))
	sem := make(chan struct{}, max(1, r.Cfg.Writers))
	var wg sync.WaitGroup
	for i := range topics {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			out[i] = r.writeOne(ctx, topics[i])
		}()
	}
	wg.Wait()
	return out
}

func (r *Runner) writeOne(ctx context.Context, t topic) drafted {
	d := drafted{topic: t}
	evidence := evidenceMap(t.Evidence)
	var lastIssues []string
	for attempt := 0; attempt < 3; attempt++ {
		if err := ctx.Err(); err != nil {
			d.failed = true
			d.issues = []string{err.Error()}
			return d
		}
		issue := strings.ReplaceAll(r.Cfg.TargetDate, "-", ".")
		draft, err := r.Gen.Generate(ctx, GenerateRequest{Topic: t.Query, Issue: issue, Feedback: lastIssues, Evidence: t.Evidence})
		if err != nil {
			lastIssues = []string{err.Error()}
			continue
		}
		resolveSourceURLs(&draft, t.Evidence)
		issues := validateDraft(&draft, evidence)
		if len(issues) == 0 {
			d.draft = draft
			d.hash = contentHash(draft.Title, sourceURLs(draft.SourceIDs, evidence))
			return d
		}
		lastIssues = issues
	}
	d.failed = true
	d.issues = lastIssues
	r.logf("drop topic %q: %v", t.Query, lastIssues)
	return d
}

func evidenceMap(ev []store.Evidence) map[int64]store.Evidence {
	m := make(map[int64]store.Evidence, len(ev))
	for _, e := range ev {
		m[e.ID] = e
	}
	return m
}

func sampleIDs(ids []int64, rate float64) []int64 {
	if rate <= 0 || len(ids) == 0 {
		return nil
	}
	step := int(1 / rate)
	if step < 1 {
		step = 1
	}
	var out []int64
	for i := 0; i < len(ids); i += step {
		out = append(out, ids[i])
	}
	return out
}

func (r *Runner) writeReview(res *Result) {
	dir := filepath.Join(r.Cfg.DataDir, res.BizDate)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	raw, _ := json.MarshalIndent(map[string]any{
		"bizDate": res.BizDate,
		"sample":  res.ReviewSample,
		"note":    "发布后抽样复核；发现问题用 withdraw 撤回单卡",
	}, "", "  ")
	_ = os.WriteFile(filepath.Join(dir, "review.json"), raw, 0o644)
}

// dryRun 用 fixture 数据跑到 QC，不写库、不调用外部接口。
func (r *Runner) dryRun(ctx context.Context, res *Result, start time.Time) (*Result, error) {
	topics, err := fixtureTopics(r.Cfg.Generate)
	if err != nil {
		return nil, err
	}
	res.Topics = len(topics)
	res.Stage = "write"
	drafts := r.writeAll(ctx, topics)
	res.Produced = len(drafts)
	passed := 0
	for _, d := range drafts {
		if !d.failed && len(d.issues) == 0 {
			passed++
			if res.FirstCardNo == 0 {
				res.FirstCardNo = 1
				raw, _ := json.MarshalIndent(d.draft, "", "  ")
				r.logf("sample draft:\n%s", string(raw))
			}
		}
	}
	res.Passed = passed
	if passed < r.Cfg.PoolMin {
		res.Status = store.RunDegraded
	} else {
		res.Status = store.RunOK
	}
	res.Stage = "dry-run"
	res.DurationMs = time.Since(start).Milliseconds()
	return res, nil
}
