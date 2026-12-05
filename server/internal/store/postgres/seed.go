package postgres

import (
	"context"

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
		                   reading_minutes, verifier, verified_at, source_count, published_at)
		VALUES ($1, $2, $3, $4, $5, $6, '导语', $7, $8, DATE '2026-12-02', $9,
		        CASE WHEN $2 = 'published' THEN now() ELSE NULL END)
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

var _ = domain.CardDraft
