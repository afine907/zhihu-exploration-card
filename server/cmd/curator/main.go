// Command curator 是每日内容生产作业。
//
// 由外部 cron 在 21:00（Asia/Shanghai）触发，为“明天”采集知乎证据、
// 调用 LLM 生成卡片、自动 QC、入库、编排候选池并预发布。
//
// 它是短生命周期进程，不常驻、不对外提供 HTTP；API 进程只读它写入的数据。
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/afine907/zhihu-exploration-card/server/internal/curator"
	"github.com/afine907/zhihu-exploration-card/server/internal/llm"
	"github.com/afine907/zhihu-exploration-card/server/internal/store"
	pgstore "github.com/afine907/zhihu-exploration-card/server/internal/store/postgres"
	sqlitestore "github.com/afine907/zhihu-exploration-card/server/internal/store/sqlite"
	"github.com/afine907/zhihu-exploration-card/server/internal/zhihucli"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		usage()
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	switch args[0] {
	case "run":
		return cmdRun(ctx, args[1:])
	case "doctor":
		return cmdDoctor(ctx, args[1:])
	case "status":
		return cmdStatus(ctx, args[1:])
	case "collect":
		return cmdCollect(ctx, args[1:])
	case "-h", "--help", "help":
		usage()
		return 0
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n", args[0])
		usage()
		return 2
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `usage: curator <command> [flags]

commands:
  run     采集 → 生成 → QC → 入库 → 编排 → 预发布
  doctor  检查数据库、知乎 CLI、额度与 LLM 配置
  status  查看某个目标日的运行与候选池
  collect 只采集并导出证据 JSON（供 agent 写作，不调用 LLM）

run flags:
  -target-date YYYY-MM-DD  目标发布日（默认上海时区明天）
  -fixture                 使用假知乎数据与假 LLM（不联网）
  -dry-run                 用 fixture 跑到 QC，不写库、不发布
  -force                   覆盖目标日已有候选池
  -global                  为每个议题额外检索全网来源
  -storage postgres|sqlite
  -limit N                 目标池容量（默认 20）
  -evidence FILE           使用已导出的证据（跳过采集）
  -drafts FILE             使用 agent 写好的卡（跳过 LLM）
`)
}

func baseConfig(fs *flag.FlagSet) *curator.Config {
	cfg := curator.DefaultConfig()
	fs.StringVar(&cfg.Storage, "storage", cfg.Storage, "postgres | sqlite")
	fs.StringVar(&cfg.TargetDate, "target-date", "", "目标发布日 YYYY-MM-DD")
	return &cfg
}

func cmdRun(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	cfg := baseConfig(fs)
	fixture := fs.Bool("fixture", false, "use fixture source and generator")
	dry := fs.Bool("dry-run", false, "run to QC only, no writes")
	force := fs.Bool("force", false, "overwrite existing pool")
	global := fs.Bool("global", false, "search global sources")
	limit := fs.Int("limit", 0, "pool target")
	evidencePath := fs.String("evidence", "", "evidence json from collect")
	draftsPath := fs.String("drafts", "", "cards json written by agent")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	cfg.Fixture = *fixture || *dry
	cfg.DryRun = *dry
	cfg.Force = *force
	cfg.Global = cfg.Global || *global
	cfg.EvidencePath = *evidencePath
	cfg.DraftsPath = *draftsPath
	if *limit > 0 {
		cfg.PoolTarget = *limit
		if cfg.Generate < *limit {
			cfg.Generate = *limit + 5
		}
	}
	cfg.ResolveTarget(time.Now())
	if !cfg.DryRun && !cfg.Fixture && cfg.DraftsPath == "" {
		if err := applyLLM(cfg); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
	}

	var st store.CuratorStore
	closer := func() {}
	if !cfg.DryRun {
		var err error
		st, closer, err = openStore(ctx, cfg.Storage)
		if err != nil {
			fmt.Fprintf(os.Stderr, "storage: %v\n", err)
			return 1
		}
		defer closer()
	}

	gen, gerr := newGenerator(*cfg)
	if gerr != nil {
		fmt.Fprintf(os.Stderr, "generator: %v\n", gerr)
		return 2
	}
	r := &curator.Runner{
		Cfg:    *cfg,
		Store:  st,
		Source: newSource(*cfg),
		Gen:    gen,
		Logf: func(format string, args ...any) {
			fmt.Fprintf(os.Stderr, "[curator] "+format+"\n", args...)
		},
	}
	res, err := r.Run(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "run failed: %v\n", err)
		return 1
	}
	out, _ := json.MarshalIndent(res, "", "  ")
	fmt.Println(string(out))
	if res.Status == store.RunFailed {
		return 1
	}
	return 0
}

func cmdDoctor(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	cfg := baseConfig(fs)
	fixture := fs.Bool("fixture", false, "skip external checks")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	cfg.ResolveTarget(time.Now())

	checks := map[string]any{"targetDate": cfg.TargetDate, "storage": cfg.Storage}
	failed := false

	probeCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	st, closer, err := openStore(probeCtx, cfg.Storage)
	if err != nil {
		checks["database"] = "fail: " + err.Error()
		failed = true
	} else {
		checks["database"] = "ok"
		if err := st.Ping(probeCtx); err != nil {
			checks["database"] = "fail: " + err.Error()
			failed = true
		}
		if run, _ := st.GetRun(probeCtx, cfg.TargetDate); run != nil {
			checks["existingRun"] = run.Status
		}
		closer()
	}

	llmErr := applyLLM(cfg)
	checks["llm"] = map[string]any{"model": cfg.LLMModel, "ready": llmErr == nil}
	if !*fixture && llmErr != nil {
		failed = true
	}

	if !*fixture {
		cli := zhihucli.New(cfg.CLIBin, cfg.CLISecret)
		checks["zhihuCli"] = cfg.CLIBin
		if quota, err := cli.Quota(probeCtx); err != nil {
			checks["quota"] = "fail: " + err.Error()
			failed = true
		} else {
			remaining := map[string]int64{}
			for _, q := range quota {
				remaining[q.APIID] = q.Remaining
			}
			checks["quota"] = remaining
		}
	}

	out, _ := json.MarshalIndent(checks, "", "  ")
	fmt.Println(string(out))
	if failed {
		return 1
	}
	return 0
}

func cmdCollect(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("collect", flag.ContinueOnError)
	cfg := baseConfig(fs)
	out := fs.String("out", "", "evidence json output path")
	limit := fs.Int("limit", 0, "max topics")
	global := fs.Bool("global", false, "search global sources")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *out == "" {
		fmt.Fprintln(os.Stderr, "collect 需要 -out <file>")
		return 2
	}
	cfg.OutPath = *out
	cfg.Global = cfg.Global || *global
	if *limit > 0 {
		cfg.Generate = *limit
	}
	cfg.ResolveTarget(time.Now())
	if err := os.MkdirAll(filepath.Dir(cfg.OutPath), 0o755); err != nil && filepath.Dir(cfg.OutPath) != "." {
		fmt.Fprintf(os.Stderr, "mkdir: %v\n", err)
		return 1
	}
	r := &curator.Runner{
		Cfg:    *cfg,
		Source: newSource(*cfg),
		Logf: func(format string, args ...any) {
			fmt.Fprintf(os.Stderr, "[curator] "+format+"\n", args...)
		},
	}
	n, calls, err := r.ExportEvidence(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "collect: %v\n", err)
		return 1
	}
	outJSON, _ := json.MarshalIndent(map[string]any{
		"bizDate": cfg.TargetDate, "topics": n, "apiCalls": calls, "out": cfg.OutPath,
	}, "", "  ")
	fmt.Println(string(outJSON))
	return 0
}

func cmdStatus(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	cfg := baseConfig(fs)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	cfg.ResolveTarget(time.Now())

	st, closer, err := openStore(ctx, cfg.Storage)
	if err != nil {
		fmt.Fprintf(os.Stderr, "storage: %v\n", err)
		return 1
	}
	defer closer()

	out := map[string]any{"targetDate": cfg.TargetDate}
	if run, rerr := st.GetRun(ctx, cfg.TargetDate); rerr == nil && run != nil {
		out["run"] = run
	}
	if ids, perr := st.PoolCardIDs(ctx, cfg.TargetDate); perr == nil {
		out["poolSize"] = len(ids)
	}
	raw, _ := json.MarshalIndent(out, "", "  ")
	fmt.Println(string(raw))
	return 0
}

// openStore 复用 API 的装配方式：PG 走迁移 + 连接池，SQLite 用内存库（测试/演示）。
func openStore(ctx context.Context, kind string) (store.CuratorStore, func(), error) {
	switch strings.ToLower(kind) {
	case "sqlite":
		sr, err := sqlitestore.NewInMemory()
		if err != nil {
			return nil, func() {}, err
		}
		return sr, func() { _ = sr.Close() }, nil
	case "postgres", "pg", "":
		pr, err := pgstore.New(pgstore.ConfigFromEnv())
		if err != nil {
			return nil, func() {}, err
		}
		if err := pr.WaitReady(ctx, 15, time.Second); err != nil {
			_ = pr.Close()
			return nil, func() {}, err
		}
		return pr, func() { _ = pr.Close() }, nil
	}
	return nil, func() {}, fmt.Errorf("未知 storage=%s", kind)
}

func applyLLM(cfg *curator.Config) error {
	if strings.TrimSpace(cfg.LLMAPIKey) == "" || strings.TrimSpace(cfg.LLMModel) == "" {
		return errors.New("LLM 未配置：请设置 LLM_API_KEY 与 LLM_MODEL（可用 -fixture 跳过）")
	}
	return nil
}

func newSource(cfg curator.Config) curator.Source {
	if cfg.Fixture {
		return curator.NewFixtureSourceForDate(cfg.TargetDate)
	}
	return zhihucli.New(cfg.CLIBin, cfg.CLISecret)
}

func newGenerator(cfg curator.Config) (curator.Generator, error) {
	if cfg.DraftsPath != "" {
		return curator.LoadDraftGenerator(cfg.DraftsPath)
	}
	if cfg.Fixture {
		return curator.NewFixtureGenerator(), nil
	}
	return curator.NewLLMGenerator(llm.New(cfg.LLMBaseURL, cfg.LLMAPIKey, cfg.LLMModel)), nil
}
