package postgres

import (
	"context"
	"fmt"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
	"github.com/afine907/zhihu-exploration-card/server/internal/store"
)

// ---------- 内容装载（Seeder 端口）----------
// 与 sqlite 适配器同一组语义，用于把 seed.Load 的演示内容装进 PG，
// 使「SQLite 与 PG 行为一致」可以由同一份断言验证。

func (r *Repo) SeedCard(c store.SeedCard) (int64, error) {
	var id int64
	err := r.db.QueryRowContext(context.Background(), `
		INSERT INTO cards (card_no, status, grade, discipline, title, summary, lead_text,
		                   reading_minutes, verifier, verified_at, source_count, published_at,
		                   origin, priority)
		VALUES ($1, $2, $3, $4, $5, $6, '导语', $7, $8, DATE '2026-12-02', $9,
		        CASE WHEN $2 = 'published' THEN now() ELSE NULL END, 'seed', 0)
		RETURNING id`,
		c.CardNo, string(c.Status), string(c.Grade), c.Discipline, c.Title, c.Summary,
		c.ReadingMinutes, c.Verifier, c.SourceCount).Scan(&id)
	return id, err
}

func (r *Repo) SetCardMeta(cardNo int32, subTopic, rationale string) error {
	_, err := r.db.ExecContext(context.Background(),
		`UPDATE cards SET sub_topic=NULLIF($1,''), grade_rationale=NULLIF($2,'') WHERE card_no=$3`,
		subTopic, rationale, cardNo)
	return err
}

func (r *Repo) SeedBlock(cardID int64, seq int16, typ, grade, payload string) (int64, error) {
	var id int64
	err := r.db.QueryRowContext(context.Background(), `
		INSERT INTO card_blocks (card_id, seq, type, grade, payload)
		VALUES ($1, $2, $3, NULLIF($4,''), $5::jsonb)
		RETURNING id`, cardID, seq, typ, grade, payload).Scan(&id)
	return id, err
}

// SeedPollBlock 内容与交互稿一致（correctKey = optimal）。
func (r *Repo) SeedPollBlock(cardID int64, seq int16) (int64, error) {
	payload := `{"eyebrow":"卡片内嵌思考 · 选一项直觉",` +
		`"question":"练习一项新技能时，哪种难度设定最容易让你忘记时间？",` +
		`"options":[{"key":"low","label":"低于当前能力 15%，轻松完成"},` +
		`{"key":"optimal","label":"高于当前能力约 4%，需要全力以赴"},` +
		`{"key":"high","label":"高于当前能力 30%，充满未知挑战"}],` +
		`"resultTitle":"实验结果吻合：4% 是最佳张力区间",` +
		`"resultBody":"此时工作记忆被完全占满，内侧前额叶的「自我评判」活动暂时下调，执行控制网络接管。",` +
		`"correctKey":"optimal"}`
	return r.SeedBlock(cardID, seq, "inline_poll", "", payload)
}

func (r *Repo) SeedSource(cardID int64, seq int16, citation, url string, peerReviewed ...bool) error {
	reviewed := true
	if len(peerReviewed) > 0 {
		reviewed = peerReviewed[0]
	}
	_, err := r.db.ExecContext(context.Background(), `
		INSERT INTO card_sources (card_id, seq, citation, url, peer_reviewed)
		VALUES ($1, $2, $3, NULLIF($4,''), $5)`, cardID, seq, citation, url, reviewed)
	return err
}

func (r *Repo) SeedPollVotes(blockID int64, option string, n int64) error {
	_, err := r.db.ExecContext(context.Background(), `
		INSERT INTO poll_option_counters (block_id, option_key, votes) VALUES ($1, $2, $3)
		ON CONFLICT (block_id, option_key)
		DO UPDATE SET votes = poll_option_counters.votes + EXCLUDED.votes`, blockID, option, n)
	return err
}

func (r *Repo) CardCount(ctx context.Context) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM cards`).Scan(&n)
	return n, err
}

func (r *Repo) SetCardStatus(ctx context.Context, cardID int64, s domain.CardStatus) error {
	_, err := r.db.ExecContext(ctx, `UPDATE cards SET status=$1 WHERE id=$2`, string(s), cardID)
	return err
}

// PruneLegacyPreset 下线旧版预置内容：删卡之前必须先删掉所有引用 cards(id)
// 且没有级联的外键行（daily_pool / user_card_draws / user_card_reads / draw_requests），
// 以及按 card_id / block_id 关联、没有外键的投票、收藏、阅读进度与选项计数。
// 整段在一个事务里执行，失败全回滚；users / sessions / zhihu_accounts 不碰。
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
		`SELECT COUNT(*) FROM cards WHERE card_no BETWEEN $1 AND $2`, minNo, maxNo).Scan(&res.Cards); err != nil {
		return res, err
	}
	if res.Cards == 0 {
		return res, nil
	}

	// 每步单独一条语句，避免 data-modifying CTE 之间看不到彼此的删除结果。
	steps := []struct {
		name string
		sql  string
		dst  *int64
	}{
		{"draw_requests", `DELETE FROM draw_requests WHERE draw_id IN (
			SELECT d.id FROM user_card_draws d JOIN cards c ON c.id = d.card_id
			 WHERE c.card_no BETWEEN $1 AND $2)`, nil},
		{"draws", `DELETE FROM user_card_draws WHERE card_id IN (
			SELECT id FROM cards WHERE card_no BETWEEN $1 AND $2)`, &res.Draws},
		{"reads", `DELETE FROM user_card_reads WHERE card_id IN (
			SELECT id FROM cards WHERE card_no BETWEEN $1 AND $2)`, &res.Reads},
		{"polls", `DELETE FROM user_card_polls WHERE card_id IN (
			SELECT id FROM cards WHERE card_no BETWEEN $1 AND $2)`, &res.Polls},
		{"progress", `DELETE FROM reading_progress WHERE card_id IN (
			SELECT id FROM cards WHERE card_no BETWEEN $1 AND $2)`, &res.Progress},
		{"collections", `DELETE FROM user_card_collections WHERE card_id IN (
			SELECT id FROM cards WHERE card_no BETWEEN $1 AND $2)`, &res.Collections},
		{"poll_counters", `DELETE FROM poll_option_counters WHERE block_id IN (
			SELECT b.id FROM card_blocks b JOIN cards c ON c.id = b.card_id
			 WHERE c.card_no BETWEEN $1 AND $2)`, nil},
		{"pool", `DELETE FROM daily_pool WHERE card_id IN (
			SELECT id FROM cards WHERE card_no BETWEEN $1 AND $2)`, nil},
		// 旧卡一旦删除，重放响应里仍会带出已不存在的卡号；清掉短暂的幂等缓存窗口。
		{"idem", `DELETE FROM idempotency_records`, nil},
	}
	for _, step := range steps {
		var args []any // idem 一步没有占位符，传参会被 pgx 拒绝
		if step.name != "idem" {
			args = []any{minNo, maxNo}
		}
		out, err := tx.ExecContext(ctx, step.sql, args...)
		if err != nil {
			return res, fmt.Errorf("prune %s: %w", step.name, err)
		}
		if step.dst != nil {
			n, _ := out.RowsAffected()
			*step.dst = n
		}
	}
	// 评论随卡片级联删除，删除前先统计，供日志与测试断言。
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM card_comments WHERE card_id IN (
		SELECT id FROM cards WHERE card_no BETWEEN $1 AND $2)`, minNo, maxNo).Scan(&res.Comments); err != nil {
		return res, err
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM cards WHERE card_no BETWEEN $1 AND $2`, minNo, maxNo); err != nil {
		return res, fmt.Errorf("prune cards: %w", err)
	}
	return res, tx.Commit()
}

var _ = domain.CardDraft
