// Package postgres 是 store.Repo 的 PostgreSQL 适配器（生产用）。
//
// 与 sqlite 适配器的关系：二者实现同一 store.Repo 端口，服务层与传输层零改动。
// 本文件只负责「连接 + 迁移 + 事务」，具体查询见 repo_impl.go / repo_user.go / repo_merge.go。
package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/afine907/zhihu-exploration-card/server/internal/store"
	_ "github.com/jackc/pgx/v5/stdlib"
)

// Repo 是 PostgreSQL 实现。
type Repo struct {
	db *sql.DB
}

// Config 连接参数。DSN 优先；为便于容器编排，也支持拆散的字段。
type Config struct {
	DSN         string
	Host        string
	Port        int
	User        string
	Password    string
	DBName      string
	SSLMode     string
	MaxOpen     int
	MaxIdle     int
	ConnMaxLife time.Duration
}

// ConfigFromEnv 从环境变量装配（12-Factor）。
// 云上托管库通常直接给 DATABASE_URL，因此 DSN 优先。
func ConfigFromEnv() Config {
	port := 5432
	if v := os.Getenv("PGPORT"); v != "" {
		if p, err := parsePort(v); err == nil {
			port = p
		}
	}
	return Config{
		DSN:      os.Getenv("DATABASE_URL"),
		Host:     envDefault("PGHOST", "127.0.0.1"),
		Port:     port,
		User:     envDefault("PGUSER", "postgres"),
		Password: os.Getenv("PGPASSWORD"),
		DBName:   envDefault("PGDATABASE", "exploration"),
		SSLMode:  envDefault("PGSSLMODE", "disable"),
		// 连接池可配：云上实例的连接数上限差异很大，硬编码容易在扩容时踩坑。
		MaxOpen: envInt("PG_MAX_OPEN", 20),
		MaxIdle: envInt("PG_MAX_IDLE", 10),
		// 生命周期必须有默认值：0 表示永不回收，云 NAT/LB 的空闲断连会让连接池
		// 长期持有已失效的 TCP 连接，表现为随机的 500。
		ConnMaxLife: envDuration("PG_CONN_MAX_LIFE", 30*time.Minute),
	}
}

// envInt 读整数环境变量，非法值回退默认值（启动期不因配置格式失败）。
func envInt(k string, def int) int {
	if v := os.Getenv(k); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			return n
		}
		log.Printf("postgres: 环境变量 %s=%q 非法，回退默认值 %d", k, v, def)
	}
	return def
}

// envDuration 读时长环境变量（如 30m、90s）。
func envDuration(k string, def time.Duration) time.Duration {
	if v := os.Getenv(k); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d >= 0 {
			return d
		}
		log.Printf("postgres: 环境变量 %s=%q 非法，回退默认值 %s", k, v, def)
	}
	return def
}

func envDefault(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func parsePort(s string) (int, error) {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("invalid port %q", s)
		}
		n = n*10 + int(r-'0')
	}
	return n, nil
}

func (c Config) dsn() string {
	if c.DSN != "" {
		return c.DSN
	}
	return fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
		c.Host, c.Port, c.User, c.Password, c.DBName, c.SSLMode)
}

// New 建立连接池并执行迁移。
func New(cfg Config) (*Repo, error) {
	if cfg.DSN == "" && cfg.User == "" {
		return nil, errors.New("postgres: 缺少连接参数（DATABASE_URL 或 PGUSER）")
	}
	db, err := sql.Open("pgx", cfg.dsn())
	if err != nil {
		return nil, err
	}
	if cfg.MaxOpen > 0 {
		db.SetMaxOpenConns(cfg.MaxOpen)
	}
	if cfg.MaxIdle > 0 {
		db.SetMaxIdleConns(cfg.MaxIdle)
	}
	db.SetConnMaxLifetime(cfg.ConnMaxLife)
	if cfg.ConnMaxLife > 0 {
		// 空闲连接也按同一尺度回收，避免池里长期趴着一批 stale 连接。
		db.SetConnMaxIdleTime(cfg.ConnMaxLife)
	}

	r := &Repo{db: db}
	if err := r.Ping(context.Background()); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("postgres: ping: %w", err)
	}
	if err := r.migrate(context.Background()); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("postgres: migrate: %w", err)
	}
	return r, nil
}

// WaitReady 在启动期做有界重试。容器编排里 API 可能先于 PG 就绪，
// 这比在 entrypoint 里 sleep 更可靠。
func (r *Repo) WaitReady(ctx context.Context, attempts int, interval time.Duration) error {
	var last error
	for i := 0; i < attempts; i++ {
		if err := r.Ping(ctx); err == nil {
			return nil
		} else {
			last = err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(interval):
		}
	}
	return last
}

func (r *Repo) Ping(ctx context.Context) error { return r.db.PingContext(ctx) }

func (r *Repo) Close() error { return r.db.Close() }

func (r *Repo) DB() *sql.DB { return r.db }

// migrate 建表 + 应用轻量迁移。
//
// 为什么必须加锁：滚动发布时两个副本会同时启动，schema 里几十条
// CREATE TABLE/INDEX IF NOT EXISTS 都要拿 DDL 锁，无条件并发执行会让后到的
// 副本长时间等待，WaitReady 超时后启动失败。advisory lock 让迁移严格串行，
// 并带上 60s deadline，避免真出问题时无限挂起。
func (r *Repo) migrate(ctx context.Context) error {
	lockCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	conn, err := r.db.Conn(lockCtx)
	if err != nil {
		return err
	}
	defer conn.Close()

	const lockKey = "ec_migrate"
	if _, err := conn.ExecContext(lockCtx, `SELECT pg_advisory_lock(hashtext($1))`, lockKey); err != nil {
		return err
	}
	defer func() {
		// 解锁必须用独立 context：调用方的 ctx 可能已经超时/取消。
		_, _ = conn.ExecContext(context.Background(), `SELECT pg_advisory_unlock(hashtext($1))`, lockKey)
	}()

	if _, err := conn.ExecContext(lockCtx, schema); err != nil {
		return err
	}
	return r.applyMigrations(lockCtx)
}

// applyMigrations 幂等的轻量迁移：记录已执行版本，重复启动不报错。
func (r *Repo) applyMigrations(ctx context.Context) error {
	for _, m := range migrations {
		var exists bool
		err := r.db.QueryRowContext(ctx,
			`SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version=$1)`, m.version).Scan(&exists)
		if err != nil {
			return err
		}
		if exists {
			continue
		}
		if _, err := r.db.ExecContext(ctx, m.sql); err != nil {
			return fmt.Errorf("migration %s: %w", m.version, err)
		}
		if _, err := r.db.ExecContext(ctx,
			`INSERT INTO schema_migrations (version) VALUES ($1) ON CONFLICT DO NOTHING`, m.version); err != nil {
			return err
		}
		log.Printf("postgres: applied migration %s", m.version)
	}
	return nil
}

type migration struct {
	version string
	sql     string
}

var migrations = []migration{{version: "20261206_read_history_daily_ten", sql: `
ALTER TABLE user_card_draws DROP CONSTRAINT IF EXISTS uk_draw_user_card;
CREATE UNIQUE INDEX IF NOT EXISTS uk_draw_user_date_card_idx ON user_card_draws(user_id,biz_date,card_id);
-- 老版本真实阅读/收藏保留；仅翻过卡背的记录不当作阅读。
INSERT INTO user_card_reads(user_id,card_id,biz_date,opened_at)
SELECT user_id,card_id,(updated_at AT TIME ZONE 'Asia/Shanghai')::date,updated_at FROM reading_progress
ON CONFLICT(user_id,card_id) DO NOTHING;
INSERT INTO user_card_reads(user_id,card_id,biz_date,opened_at)
SELECT user_id,card_id,(collected_at AT TIME ZONE 'Asia/Shanghai')::date,collected_at FROM user_card_collections
ON CONFLICT(user_id,card_id) DO NOTHING;
`}, {version: "20261207_curator", sql: `
-- 生成卡的来源与去重字段
ALTER TABLE cards ADD COLUMN IF NOT EXISTS origin TEXT NOT NULL DEFAULT 'manual';
ALTER TABLE cards ADD COLUMN IF NOT EXISTS run_id BIGINT;
ALTER TABLE cards ADD COLUMN IF NOT EXISTS content_hash TEXT;
CREATE UNIQUE INDEX IF NOT EXISTS uk_cards_content_hash ON cards(content_hash) WHERE content_hash IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_cards_published_at ON cards(published_at);
-- 跨天复用：删掉全局唯一索引，改为「每天一张卡最多一次」
DROP INDEX IF EXISTS uk_daily_pool_card;
CREATE UNIQUE INDEX IF NOT EXISTS uk_daily_pool_date_card ON daily_pool(biz_date, card_id);
CREATE INDEX IF NOT EXISTS idx_daily_pool_card_date ON daily_pool(card_id, biz_date DESC);
`}, {version: "20261207_priority", sql: `
-- 预置卡 priority=0 先发，Agent 卡 priority=1 后发。
ALTER TABLE cards ADD COLUMN IF NOT EXISTS priority SMALLINT NOT NULL DEFAULT 0;
UPDATE cards SET priority=1 WHERE origin='agent';
UPDATE cards SET origin='seed' WHERE card_no BETWEEN 101 AND 115 AND origin='manual';
CREATE INDEX IF NOT EXISTS idx_cards_priority_status ON cards(priority, status);
`}}

// schema 与 SQLite DDL 同构，只做方言替换：
//   - INTEGER PRIMARY KEY AUTOINCREMENT        → BIGINT GENERATED BY DEFAULT AS IDENTITY
//   - TEXT 存时间戳                            → TIMESTAMPTZ（可直接比较/排序）
//   - 部分唯一索引 WHERE                       → PG 原生支持，语义不变
//   - INTEGER 存布尔                           → BOOLEAN
const schema = `
CREATE TABLE IF NOT EXISTS schema_migrations (
  version    TEXT PRIMARY KEY,
  applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS users (
  id             BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
  is_guest       BOOLEAN NOT NULL DEFAULT TRUE,
  device_id      TEXT,
  zhihu_open_id  TEXT,
  nickname       TEXT NOT NULL DEFAULT '访客读者',
  avatar_url     TEXT,
  merged_into    BIGINT,
  created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- 游客设备号唯一，且只在 is_guest 记录上生效（合并后的历史游客可复用设备号）
CREATE UNIQUE INDEX IF NOT EXISTS uk_users_device
  ON users(device_id) WHERE device_id IS NOT NULL AND is_guest;
CREATE UNIQUE INDEX IF NOT EXISTS uk_users_zhihu
  ON users(zhihu_open_id) WHERE zhihu_open_id IS NOT NULL;

-- 知乎身份与 OAuth 令牌。一个应用用户最多绑定一个知乎账号，主键即 user_id。
-- 令牌只做服务端内用，查询时不得透出到接口响应。
CREATE TABLE IF NOT EXISTS zhihu_accounts (
  user_id          BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  uid              TEXT NOT NULL,
  hash_id          TEXT,
  fullname         TEXT NOT NULL DEFAULT '',
  avatar_url       TEXT,
  headline         TEXT,
  description      TEXT,
  access_token     TEXT NOT NULL,
  token_expires_at TIMESTAMPTZ,
  updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_zhihu_accounts_uid ON zhihu_accounts(uid);

CREATE TABLE IF NOT EXISTS cards (
  id               BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
  card_no          INTEGER NOT NULL,
  status           TEXT NOT NULL,
  grade            TEXT NOT NULL,
  discipline       TEXT NOT NULL,
  sub_topic        TEXT,
  title            TEXT NOT NULL,
  summary          TEXT NOT NULL,
  lead_text        TEXT NOT NULL DEFAULT '',
  reading_minutes  SMALLINT NOT NULL DEFAULT 3,
  verifier         TEXT NOT NULL DEFAULT '知乎专业编辑部',
  verified_at      DATE NOT NULL,
  grade_rationale  TEXT,
  source_count     SMALLINT NOT NULL DEFAULT 0,
  published_at     TIMESTAMPTZ,
  origin           TEXT NOT NULL DEFAULT 'manual',
  priority         SMALLINT NOT NULL DEFAULT 0,
  run_id           BIGINT,
  content_hash     TEXT
);
CREATE UNIQUE INDEX IF NOT EXISTS uk_cards_card_no ON cards(card_no);
CREATE INDEX IF NOT EXISTS idx_cards_status_grade ON cards(status, grade);
CREATE INDEX IF NOT EXISTS idx_cards_priority_status ON cards(priority, status);
CREATE UNIQUE INDEX IF NOT EXISTS uk_cards_content_hash ON cards(content_hash) WHERE content_hash IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_cards_published_at ON cards(published_at);

CREATE TABLE IF NOT EXISTS card_blocks (
  id       BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
  card_id  BIGINT NOT NULL REFERENCES cards(id) ON DELETE CASCADE,
  seq      SMALLINT NOT NULL,
  type     TEXT NOT NULL,
  grade    TEXT,
  payload  JSONB NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS uk_card_blocks_seq ON card_blocks(card_id, seq);

CREATE TABLE IF NOT EXISTS card_sources (
  id             BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
  card_id        BIGINT NOT NULL REFERENCES cards(id) ON DELETE CASCADE,
  seq            SMALLINT NOT NULL,
  citation       TEXT NOT NULL,
  url            TEXT,
  peer_reviewed  BOOLEAN NOT NULL DEFAULT TRUE
);
CREATE UNIQUE INDEX IF NOT EXISTS uk_card_sources_seq ON card_sources(card_id, seq);

CREATE TABLE IF NOT EXISTS card_comments (
  id BIGSERIAL PRIMARY KEY,
  card_id BIGINT NOT NULL REFERENCES cards(id) ON DELETE CASCADE,
  user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  client_key TEXT NOT NULL,
  body TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE(user_id, card_id, client_key)
);
CREATE INDEX IF NOT EXISTS idx_comments_card_id ON card_comments(card_id, id DESC);

CREATE TABLE IF NOT EXISTS daily_pool (
  biz_date    DATE NOT NULL,
  seq         SMALLINT NOT NULL,
  card_id     BIGINT NOT NULL REFERENCES cards(id),
  score       REAL,
  score_meta  JSONB,
  locked_by   BIGINT,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (biz_date, seq)
);
-- 允许跨天复用：同一张卡每天最多入池一次，不再全局唯一。
CREATE UNIQUE INDEX IF NOT EXISTS uk_daily_pool_date_card ON daily_pool(biz_date, card_id);
CREATE INDEX IF NOT EXISTS idx_daily_pool_card_date ON daily_pool(card_id, biz_date DESC);

CREATE TABLE IF NOT EXISTS user_card_draws (
  id        BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
  user_id   BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  biz_date  DATE NOT NULL,
  card_id   BIGINT NOT NULL REFERENCES cards(id),
  pool_seq  SMALLINT NOT NULL,
  drawn_at  TIMESTAMPTZ NOT NULL,
  client    TEXT,
  CONSTRAINT uk_draw_user_date_card UNIQUE (user_id, biz_date, card_id)
);
CREATE INDEX IF NOT EXISTS idx_draws_user_date ON user_card_draws(user_id, biz_date);
CREATE INDEX IF NOT EXISTS idx_draws_user_time ON user_card_draws(user_id, biz_date DESC, drawn_at DESC);
-- 轨迹分页按 (user_id, id DESC) 翻页；没有这条索引时 PG 会先按 user_id 过滤再内存排序。
CREATE INDEX IF NOT EXISTS idx_draws_user_id_id ON user_card_draws(user_id, id DESC);


CREATE TABLE IF NOT EXISTS user_card_reads (
  id BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
  user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  card_id BIGINT NOT NULL REFERENCES cards(id),
  biz_date DATE NOT NULL,
  opened_at TIMESTAMPTZ NOT NULL,
  UNIQUE(user_id, card_id)
);
CREATE INDEX IF NOT EXISTS idx_reads_user ON user_card_reads(user_id, id DESC);
CREATE TABLE IF NOT EXISTS draw_requests (
  user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  request_key TEXT NOT NULL,
  draw_id BIGINT NOT NULL REFERENCES user_card_draws(id),
  PRIMARY KEY(user_id, request_key)
);

CREATE TABLE IF NOT EXISTS user_card_polls (
  user_id     BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  card_id     BIGINT NOT NULL,
  block_id    BIGINT NOT NULL,
  option_key  TEXT NOT NULL,
  voted_at    TIMESTAMPTZ NOT NULL,
  PRIMARY KEY (user_id, block_id)
);

CREATE TABLE IF NOT EXISTS poll_option_counters (
  block_id    BIGINT NOT NULL,
  option_key  TEXT NOT NULL,
  votes       BIGINT NOT NULL DEFAULT 0,
  PRIMARY KEY (block_id, option_key)
);

CREATE TABLE IF NOT EXISTS user_card_collections (
  user_id       BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  card_id       BIGINT NOT NULL,
  collected_at  TIMESTAMPTZ NOT NULL,
  PRIMARY KEY (user_id, card_id)
);

CREATE TABLE IF NOT EXISTS reading_progress (
  user_id       BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  card_id       BIGINT NOT NULL,
  max_pct       SMALLINT NOT NULL DEFAULT 0,
  dwell_ms      BIGINT NOT NULL DEFAULT 0,
  completed_at  TIMESTAMPTZ,
  updated_at    TIMESTAMPTZ NOT NULL,
  PRIMARY KEY (user_id, card_id)
);

-- 幂等记录：从进程内 map 外置到库，容器重启/多实例都保持语义。
CREATE TABLE IF NOT EXISTS idempotency_records (
  key           TEXT PRIMARY KEY,
  user_id       BIGINT NOT NULL DEFAULT 0,
  request_hash  TEXT NOT NULL,
  response      JSONB NOT NULL,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_idem_created ON idempotency_records(created_at);

-- 会话：从进程内 map 外置到库，支持多副本与滚动发布不掉登录态。
CREATE TABLE IF NOT EXISTS sessions (
  id          TEXT PRIMARY KEY,
  user_id     BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  expires_at  TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_sessions_user ON sessions(user_id);
CREATE INDEX IF NOT EXISTS idx_sessions_expires ON sessions(expires_at);

-- ---------- 内容生产（cmd/curator） ----------
CREATE TABLE IF NOT EXISTS generation_runs (
  id             BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
  biz_date       DATE NOT NULL,
  status         TEXT NOT NULL,
  stage          TEXT NOT NULL,
  target_count   INT  NOT NULL DEFAULT 0,
  produced_count INT  NOT NULL DEFAULT 0,
  passed_count   INT  NOT NULL DEFAULT 0,
  pooled_count   INT  NOT NULL DEFAULT 0,
  recycled_count INT  NOT NULL DEFAULT 0,
  quota_used     INT  NOT NULL DEFAULT 0,
  model          TEXT,
  prompt_version TEXT,
  started_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
  finished_at    TIMESTAMPTZ,
  error          TEXT
);
CREATE UNIQUE INDEX IF NOT EXISTS uk_generation_runs_date ON generation_runs(biz_date);

CREATE TABLE IF NOT EXISTS evidence_items (
  id           BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
  run_id       BIGINT,
  provider     TEXT NOT NULL,
  query        TEXT,
  url          TEXT NOT NULL,
  title        TEXT,
  author       TEXT,
  content_text TEXT,
  content_hash TEXT NOT NULL,
  fetched_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS uk_evidence_items_hash ON evidence_items(content_hash);
CREATE INDEX IF NOT EXISTS idx_evidence_items_run ON evidence_items(run_id);

CREATE TABLE IF NOT EXISTS card_evidence (
  card_id     BIGINT NOT NULL REFERENCES cards(id) ON DELETE CASCADE,
  evidence_id BIGINT NOT NULL REFERENCES evidence_items(id) ON DELETE CASCADE,
  PRIMARY KEY (card_id, evidence_id)
);
`

func isUniqueErr(err error) bool {
	if err == nil {
		return false
	}
	// pgx 通过 SQLSTATE 表达，23505 = unique_violation
	var pgErr interface{ SQLState() string }
	if errors.As(err, &pgErr) {
		return pgErr.SQLState() == "23505"
	}
	msg := err.Error()
	return strings.Contains(msg, "duplicate key value violates unique constraint") ||
		strings.Contains(msg, "SQLSTATE 23505")
}

var _ store.Repo = (*Repo)(nil)
var _ store.Seeder = (*Repo)(nil)
