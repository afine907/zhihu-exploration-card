// Command api 启动探索卡 API 服务。
//
// 存储选择由环境变量驱动（12-Factor），同一份二进制可在本机 SQLite 与
// 云上 PostgreSQL 之间切换：
//
//	STORAGE=postgres（默认）+ DATABASE_URL  → PostgreSQL
//	STORAGE=sqlite                          → 纯 Go 内存 SQLite（演示/测试）
//
// 会话与幂等记录跟随存储选择：PG 模式外置到库（支持多副本与容器重启），
// SQLite 模式退化为进程内实现（单机语义完全够用）。
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/afine907/zhihu-exploration-card/server/internal/seed"
	"github.com/afine907/zhihu-exploration-card/server/internal/service/today"
	"github.com/afine907/zhihu-exploration-card/server/internal/store"
	pgstore "github.com/afine907/zhihu-exploration-card/server/internal/store/postgres"
	sqlitestore "github.com/afine907/zhihu-exploration-card/server/internal/store/sqlite"
	httpapi "github.com/afine907/zhihu-exploration-card/server/internal/transport/http"
	"github.com/afine907/zhihu-exploration-card/server/internal/zhihu"
)

func envBool(key string, def bool) bool {
	switch strings.ToLower(os.Getenv(key)) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	}
	return def
}

func envStr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// stack 把「仓储 + 内容装载 + 会话 + 幂等」一次装配到位，
// 让两种存储只在下面 switch 里分叉一次。
// 构建期注入的版本信息（见 deploy/Dockerfile 的 -ldflags -X）。
// 线上排查「这个实例到底跑的哪个提交」时先看启动日志第一行。
var (
	version   = "dev"
	commit    = "unknown"
	buildTime = "unknown"
)

type stack struct {
	repo     store.Repo
	seeder   store.Seeder
	sessions httpapi.SessionStore
	idem     today.IdemStore
	closer   func() error
	name     string
}

func main() {
	addr := flag.String("addr", envStr("LISTEN_ADDR", "127.0.0.1:8787"), "监听地址")
	fixedNow := flag.String("fixed-now", os.Getenv("FIXED_NOW"), "固定时钟 RFC3339，用于演示（空=真实时间）")
	withSeed := flag.Bool("seed", envBool("SEED", true), "装载演示数据")
	webDir := flag.String("web", envStr("WEB_DIR", ""), "前端静态产物目录（可选，用于同源托管）")
	storage := flag.String("storage", envStr("STORAGE", "postgres"), "存储后端：postgres | sqlite")
	contentSet := flag.String("content-set", envStr("CONTENT_SET", "illustrated"), "演示内容：illustrated（默认）；legacy 为废弃别名")
	flag.Parse()
	switch *contentSet {
	case "illustrated", "preset":
	case "legacy":
		log.Printf("warning: content-set=legacy 已废弃，旧版预置卡启动时会被清理，按 illustrated 处理")
	default:
		log.Fatalf("content-set 只支持 illustrated（legacy 为废弃别名），收到 %q", *contentSet)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := buildStack(ctx, *storage)
	if err != nil {
		log.Fatalf("init storage: %v", err)
	}
	defer func() {
		if st.closer != nil {
			_ = st.closer()
		}
	}()

	bizDate := today.BizDateAt(time.Now())
	if *fixedNow != "" {
		if t, perr := time.Parse(time.RFC3339, *fixedNow); perr == nil {
			bizDate = today.BizDateAt(t)
		} else {
			log.Printf("warning: -fixed-now 解析失败（%v），改用真实时间", perr)
		}
	}

	if *withSeed {
		if err := seed.Load(ctx, st.seeder, bizDate); err != nil {
			log.Fatalf("seed: %v", err)
		}
		log.Printf("seeded daily pool for %s (%d preset cards, content-set=%s)", bizDate, seed.PresetCardCount, *contentSet)
	}

	// 知乎 OAuth：凭证默认取自源码内置值，环境变量可覆盖（见 internal/zhihu/config.go）。
	zhihuCfg := zhihu.ConfigFromEnv()
	zhihuClient := zhihu.New(zhihuCfg)
	log.Printf("zhihu oauth ready=%v, user-data ready=%v, redirect=%q",
		zhihuCfg.OAuthReady(), zhihuCfg.UserDataReady(), zhihuCfg.RedirectURI)

	router := httpapi.NewRouter(httpapi.Deps{
		Repo:           st.repo,
		FixedNow:       *fixedNow,
		WebDir:         *webDir,
		Sessions:       st.sessions,
		IdemStore:      st.idem,
		CookieSecure:   envBool("COOKIE_SECURE", true),
		AllowedOrigins: splitCSV(os.Getenv("ALLOWED_ORIGINS")),
		Zhihu:          zhihuClient,
		ZhihuConfig:    zhihuCfg,
	})

	srv := &http.Server{
		Addr:              *addr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Printf("zhihu-exploration-card api listening on http://%s (storage=%s, bizDate=%s, version=%s, commit=%s, built=%s)",
			*addr, st.name, bizDate, version, commit, buildTime)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("serve: %v", err)
		}
	}()

	<-ctx.Done()
	log.Printf("shutting down...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("graceful shutdown failed: %v", err)
	}
	log.Printf("bye")
}

func splitCSV(v string) []string {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func buildStack(ctx context.Context, kind string) (*stack, error) {
	switch strings.ToLower(kind) {
	case "sqlite":
		sr, err := sqlitestore.NewInMemory()
		if err != nil {
			return nil, err
		}
		log.Printf("storage: sqlite (in-memory, 单机演示模式)")
		return &stack{
			repo: sr, seeder: sr,
			sessions: httpapi.NewSessionStore(),
			idem:     today.NewMemIdemStore(),
			closer:   sr.Close,
			name:     "sqlite",
		}, nil

	case "postgres", "pg":
		pr, err := pgstore.New(pgstore.ConfigFromEnv())
		if err != nil {
			return nil, err
		}
		// 编排里 API 常早于 PG 就绪，有界等待比 sleep 可靠。
		if err := pr.WaitReady(ctx, 30, time.Second); err != nil {
			_ = pr.Close()
			return nil, err
		}
		log.Printf("storage: postgres")
		return &stack{
			repo: pr, seeder: pr,
			sessions: httpapi.NewPGSessionStore(pr.DB()),
			idem:     today.NewPGIdemStore(pr.DB()),
			closer:   pr.Close,
			name:     "postgres",
		}, nil
	}
	return nil, errors.New("未知 STORAGE=" + kind + "（支持 postgres / sqlite）")
}
