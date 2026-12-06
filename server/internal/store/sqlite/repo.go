// Package sqlite 是 store.Repo 的 SQLite 实现。
// 用途：本机无 Docker/PG 时跑真实 SQL 集成测试（唯一约束、事务、并发语义均真实生效）。
// 生产适配器见 internal/store/postgres，二者共用同一 Repo 接口。
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"sync/atomic"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
	"github.com/afine907/zhihu-exploration-card/server/internal/store"
	_ "github.com/glebarez/sqlite"
)

// dbSeq 保证同进程内每个内存库名唯一（见 NewInMemory 的 BUG-7 注释）。
var dbSeq uint64

type Repo struct {
	db *sql.DB
}

// NewInMemory 建库 + 建表。dsn 加 cache=shared 以支持多连接并发测试。
func NewInMemory() (*Repo, error) {
	// BUG-7：原来用 time.Now().UnixNano() 命名内存库。
	// 并发建库时（多个测试包同时跑）纳秒可能相同，于是不同测试共享了同一个
	// cache=shared 内存库，相互看见对方的数据 —— 表现为单独跑全绿、go test ./... 偶发失败。
	// 改为全局原子计数器 + 进程 PID，保证同进程内唯一、跨进程不冲突。
	dsn := fmt.Sprintf(
		"file:testdb_%d_%d?mode=memory&cache=shared&_pragma=busy_timeout(5000)",
		os.Getpid(), atomic.AddUint64(&dbSeq, 1),
	)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// 内存库在最后一个连接关闭时销毁，因此限制为单连接会阻塞并发测试；
	// SQLite 写入串行由 busy_timeout + 单写锁保证。
	db.SetMaxOpenConns(1)
	r := &Repo{db: db}
	if err := r.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return r, nil
}

func (r *Repo) Close() error { return r.db.Close() }

func (r *Repo) DB() *sql.DB { return r.db }

func (r *Repo) migrate() error {
	_, err := r.db.Exec(schema)
	return err
}

// schema 与 PostgreSQL DDL（技术方案 3.2）保持同构，仅类型按 SQLite 方言调整。
const schema = `
CREATE TABLE IF NOT EXISTS users (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  is_guest INTEGER NOT NULL DEFAULT 1,
  device_id TEXT,
  zhihu_open_id TEXT,
  nickname TEXT NOT NULL DEFAULT '访客读者',
  avatar_url TEXT,
  merged_into INTEGER,
  created_at TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS uk_users_device ON users(device_id) WHERE device_id IS NOT NULL AND is_guest = 1;
CREATE UNIQUE INDEX IF NOT EXISTS uk_users_zhihu ON users(zhihu_open_id) WHERE zhihu_open_id IS NOT NULL;

-- 知乎身份与 OAuth 令牌。一个应用用户最多绑定一个知乎账号，主键即 user_id。
-- 令牌只做服务端内用，查询时不得透出到接口响应。
CREATE TABLE IF NOT EXISTS zhihu_accounts (
  user_id          INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  uid              TEXT NOT NULL,
  hash_id          TEXT,
  fullname         TEXT NOT NULL DEFAULT '',
  avatar_url       TEXT,
  headline         TEXT,
  description      TEXT,
  access_token     TEXT NOT NULL,
  token_expires_at TEXT,
  updated_at       TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_zhihu_accounts_uid ON zhihu_accounts(uid);

CREATE TABLE IF NOT EXISTS cards (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  card_no INTEGER NOT NULL,
  status TEXT NOT NULL,
  grade TEXT NOT NULL,
  discipline TEXT NOT NULL,
  sub_topic TEXT,
  title TEXT NOT NULL,
  summary TEXT NOT NULL,
  lead_text TEXT NOT NULL DEFAULT '',
  reading_minutes INTEGER NOT NULL DEFAULT 3,
  verifier TEXT NOT NULL DEFAULT '知乎专业编辑部',
  verified_at TEXT NOT NULL,
  grade_rationale TEXT,
  source_count INTEGER NOT NULL DEFAULT 0,
  published_at TEXT,
  origin TEXT NOT NULL DEFAULT 'manual',
  priority INTEGER NOT NULL DEFAULT 0,
  run_id INTEGER,
  content_hash TEXT
);
CREATE UNIQUE INDEX IF NOT EXISTS uk_cards_card_no ON cards(card_no);
CREATE INDEX IF NOT EXISTS idx_cards_priority_status ON cards(priority, status);
CREATE UNIQUE INDEX IF NOT EXISTS uk_cards_content_hash ON cards(content_hash) WHERE content_hash IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_cards_published_at ON cards(published_at);

CREATE TABLE IF NOT EXISTS card_blocks (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  card_id INTEGER NOT NULL REFERENCES cards(id) ON DELETE CASCADE,
  seq INTEGER NOT NULL,
  type TEXT NOT NULL,
  grade TEXT,
  payload TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS uk_card_blocks_seq ON card_blocks(card_id, seq);

CREATE TABLE IF NOT EXISTS card_sources (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  card_id INTEGER NOT NULL REFERENCES cards(id) ON DELETE CASCADE,
  seq INTEGER NOT NULL,
  citation TEXT NOT NULL,
  url TEXT,
  peer_reviewed INTEGER NOT NULL DEFAULT 1
);
CREATE UNIQUE INDEX IF NOT EXISTS uk_card_sources_seq ON card_sources(card_id, seq);

CREATE TABLE IF NOT EXISTS card_comments (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  card_id INTEGER NOT NULL REFERENCES cards(id) ON DELETE CASCADE,
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  client_key TEXT NOT NULL,
  body TEXT NOT NULL,
  created_at TEXT NOT NULL,
  UNIQUE(user_id, card_id, client_key)
);
CREATE INDEX IF NOT EXISTS idx_comments_card_id ON card_comments(card_id, id DESC);

CREATE TABLE IF NOT EXISTS daily_pool (
  biz_date TEXT NOT NULL,
  seq INTEGER NOT NULL,
  card_id INTEGER NOT NULL REFERENCES cards(id),
  score REAL,
  score_meta TEXT,
  locked_by INTEGER,
  created_at TEXT NOT NULL,
  PRIMARY KEY (biz_date, seq)
);
CREATE UNIQUE INDEX IF NOT EXISTS uk_daily_pool_date_card ON daily_pool(biz_date, card_id);
CREATE INDEX IF NOT EXISTS idx_daily_pool_card_date ON daily_pool(card_id, biz_date DESC);

CREATE TABLE IF NOT EXISTS user_card_draws (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  biz_date TEXT NOT NULL,
  card_id INTEGER NOT NULL REFERENCES cards(id),
  pool_seq INTEGER NOT NULL,
  drawn_at TEXT NOT NULL,
  client TEXT,
  CONSTRAINT uk_draw_user_date_card UNIQUE (user_id, biz_date, card_id)
);
CREATE INDEX IF NOT EXISTS idx_draws_user_date ON user_card_draws(user_id, biz_date);
CREATE INDEX IF NOT EXISTS idx_draws_user_time ON user_card_draws(user_id, biz_date DESC, drawn_at DESC);


CREATE TABLE IF NOT EXISTS user_card_reads (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  card_id INTEGER NOT NULL REFERENCES cards(id),
  biz_date TEXT NOT NULL,
  opened_at TEXT NOT NULL,
  UNIQUE(user_id, card_id)
);
CREATE INDEX IF NOT EXISTS idx_reads_user ON user_card_reads(user_id, id DESC);
CREATE TABLE IF NOT EXISTS draw_requests (
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  request_key TEXT NOT NULL,
  draw_id INTEGER NOT NULL REFERENCES user_card_draws(id),
  PRIMARY KEY(user_id, request_key)
);

CREATE TABLE IF NOT EXISTS user_card_polls (
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  card_id INTEGER NOT NULL,
  block_id INTEGER NOT NULL,
  option_key TEXT NOT NULL,
  voted_at TEXT NOT NULL,
  PRIMARY KEY (user_id, block_id)
);
CREATE TABLE IF NOT EXISTS poll_option_counters (
  block_id INTEGER NOT NULL,
  option_key TEXT NOT NULL,
  votes INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (block_id, option_key)
);

CREATE TABLE IF NOT EXISTS user_card_collections (
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  card_id INTEGER NOT NULL,
  collected_at TEXT NOT NULL,
  PRIMARY KEY (user_id, card_id)
);

CREATE TABLE IF NOT EXISTS reading_progress (
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  card_id INTEGER NOT NULL,
  max_pct INTEGER NOT NULL DEFAULT 0,
  dwell_ms INTEGER NOT NULL DEFAULT 0,
  completed_at TEXT,
  updated_at TEXT NOT NULL,
  PRIMARY KEY (user_id, card_id)
);

CREATE TABLE IF NOT EXISTS idempotency_records (
  key TEXT PRIMARY KEY,
  request_hash TEXT NOT NULL,
  response TEXT NOT NULL,
  created_at TEXT NOT NULL
);

-- 内容生产（cmd/curator）
CREATE TABLE IF NOT EXISTS generation_runs (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  biz_date TEXT NOT NULL,
  status TEXT NOT NULL,
  stage TEXT NOT NULL,
  target_count INTEGER NOT NULL DEFAULT 0,
  produced_count INTEGER NOT NULL DEFAULT 0,
  passed_count INTEGER NOT NULL DEFAULT 0,
  pooled_count INTEGER NOT NULL DEFAULT 0,
  recycled_count INTEGER NOT NULL DEFAULT 0,
  quota_used INTEGER NOT NULL DEFAULT 0,
  model TEXT,
  prompt_version TEXT,
  started_at TEXT NOT NULL,
  finished_at TEXT,
  error TEXT
);
CREATE UNIQUE INDEX IF NOT EXISTS uk_generation_runs_date ON generation_runs(biz_date);

CREATE TABLE IF NOT EXISTS evidence_items (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  run_id INTEGER,
  provider TEXT NOT NULL,
  query TEXT,
  url TEXT NOT NULL,
  title TEXT,
  author TEXT,
  content_text TEXT,
  content_hash TEXT NOT NULL,
  fetched_at TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS uk_evidence_items_hash ON evidence_items(content_hash);
CREATE INDEX IF NOT EXISTS idx_evidence_items_run ON evidence_items(run_id);

CREATE TABLE IF NOT EXISTS card_evidence (
  card_id INTEGER NOT NULL REFERENCES cards(id) ON DELETE CASCADE,
  evidence_id INTEGER NOT NULL REFERENCES evidence_items(id) ON DELETE CASCADE,
  PRIMARY KEY (card_id, evidence_id)
);
`

// ---------- 测试辅助（仅在测试中使用）----------

// SeedCard 别名保留原有调用点，真实定义在 store 包（适配器共用）。
type SeedCard = store.SeedCard

func (r *Repo) SeedCard(c SeedCard) (int64, error) {
	res, err := r.db.Exec(`INSERT INTO cards
		(card_no,status,grade,discipline,title,summary,lead_text,reading_minutes,verifier,verified_at,source_count,published_at,origin,priority)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		c.CardNo, string(c.Status), string(c.Grade), c.Discipline, c.Title, c.Summary, "导语",
		c.ReadingMinutes, c.Verifier, "2026-12-02", c.SourceCount, "2026-12-02T00:00:00Z", "seed", 0)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (r *Repo) CardCount(ctx context.Context) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM cards`).Scan(&n)
	return n, err
}

func (r *Repo) SetCardStatus(ctx context.Context, cardID int64, s domain.CardStatus) error {
	_, err := r.db.ExecContext(ctx, `UPDATE cards SET status=? WHERE id=?`, string(s), cardID)
	return err
}

// PruneLegacyPreset 与 postgres 适配器同一组删除语义：先删所有引用旧卡且无级联的外键行，
// 再删卡片本身（blocks / sources / comments 随之级联）。用户与会话保留。
func (r *Repo) PruneLegacyPreset(ctx context.Context, minNo, maxNo int32) (res store.PruneResult, err error) {
	if minNo > maxNo {
		return res, fmt.Errorf("区间非法: %d..%d", minNo, maxNo)
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return res, err
	}
	defer func() { _ = tx.Rollback() }()

	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM cards WHERE card_no BETWEEN ? AND ?`, minNo, maxNo).Scan(&res.Cards); err != nil {
		return res, err
	}
	if res.Cards == 0 {
		return res, nil
	}

	steps := []struct {
		name string
		sql  string
		dst  *int64
	}{
		{"draw_requests", `DELETE FROM draw_requests WHERE draw_id IN (
			SELECT d.id FROM user_card_draws d JOIN cards c ON c.id = d.card_id
			 WHERE c.card_no BETWEEN ? AND ?)`, nil},
		{"draws", `DELETE FROM user_card_draws WHERE card_id IN (
			SELECT id FROM cards WHERE card_no BETWEEN ? AND ?)`, &res.Draws},
		{"reads", `DELETE FROM user_card_reads WHERE card_id IN (
			SELECT id FROM cards WHERE card_no BETWEEN ? AND ?)`, &res.Reads},
		{"polls", `DELETE FROM user_card_polls WHERE card_id IN (
			SELECT id FROM cards WHERE card_no BETWEEN ? AND ?)`, &res.Polls},
		{"progress", `DELETE FROM reading_progress WHERE card_id IN (
			SELECT id FROM cards WHERE card_no BETWEEN ? AND ?)`, &res.Progress},
		{"collections", `DELETE FROM user_card_collections WHERE card_id IN (
			SELECT id FROM cards WHERE card_no BETWEEN ? AND ?)`, &res.Collections},
		{"poll_counters", `DELETE FROM poll_option_counters WHERE block_id IN (
			SELECT b.id FROM card_blocks b JOIN cards c ON c.id = b.card_id
			 WHERE c.card_no BETWEEN ? AND ?)`, nil},
		{"pool", `DELETE FROM daily_pool WHERE card_id IN (
			SELECT id FROM cards WHERE card_no BETWEEN ? AND ?)`, nil},
		{"idem", `DELETE FROM idempotency_records`, nil},
	}
	for _, step := range steps {
		var out sql.Result
		if step.name == "idem" {
			out, err = tx.ExecContext(ctx, step.sql)
		} else {
			out, err = tx.ExecContext(ctx, step.sql, minNo, maxNo)
		}
		if err != nil {
			return res, fmt.Errorf("prune %s: %w", step.name, err)
		}
		if step.dst != nil {
			n, _ := out.RowsAffected()
			*step.dst = n
		}
	}
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM card_comments WHERE card_id IN (
		SELECT id FROM cards WHERE card_no BETWEEN ? AND ?)`, minNo, maxNo).Scan(&res.Comments); err != nil {
		return res, err
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM cards WHERE card_no BETWEEN ? AND ?`, minNo, maxNo); err != nil {
		return res, fmt.Errorf("prune cards: %w", err)
	}
	return res, tx.Commit()
}

func isUniqueErr(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return contains(msg, "UNIQUE constraint failed") || contains(msg, "constraint failed")
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

var _ store.Repo = (*Repo)(nil)
var _ store.Seeder = (*Repo)(nil)
var _ = errors.Is
