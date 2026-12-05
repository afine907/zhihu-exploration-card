package sqlite

import (
	"context"
	"database/sql"
	"time"
)

// IsCardPooled 该卡是否被编排进任何一天的候选池（越权判定用，见 card 服务 canRead）。
func (r *Repo) IsCardPooled(ctx context.Context, cardID int64) (bool, error) {
	var n int
	err := r.db.QueryRowContext(ctx, `SELECT 1 FROM daily_pool WHERE card_id=? LIMIT 1`, cardID).Scan(&n)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (r *Repo) BlockPayload(ctx context.Context, blockID int64) ([]byte, error) {
	var payload string
	err := r.db.QueryRowContext(ctx, `SELECT payload FROM card_blocks WHERE id=?`, blockID).Scan(&payload)
	if err != nil {
		return nil, err
	}
	return []byte(payload), nil
}

// ---------- 测试/种子辅助 ----------

// SeedPollBlock 造一个 inline_poll 区块，correctKey = optimal（与交互稿一致）。
func (r *Repo) SeedPollBlock(cardID int64, seq int16) (int64, error) {
	payload := `{"eyebrow":"卡片内嵌思考 · 选一项直觉",` +
		`"question":"练习一项新技能时，哪种难度设定最容易让你忘记时间？",` +
		`"options":[{"key":"low","label":"低于当前能力 15%，轻松完成"},` +
		`{"key":"optimal","label":"高于当前能力约 4%，需要全力以赴"},` +
		`{"key":"high","label":"高于当前能力 30%，充满未知挑战"}],` +
		`"resultTitle":"实验结果吻合：4% 是最佳张力区间",` +
		`"resultBody":"此时工作记忆被完全占满，内侧前额叶的「自我评判」活动暂时下调，执行控制网络接管。",` +
		`"correctKey":"optimal"}`
	res, err := r.db.Exec(`INSERT INTO card_blocks (card_id,seq,type,payload) VALUES (?,?,?,?)`,
		cardID, seq, "inline_poll", payload)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// SeedBlock 造一个普通正文区块。
func (r *Repo) SeedBlock(cardID int64, seq int16, typ, grade, payload string) (int64, error) {
	var g any
	if grade != "" {
		g = grade
	}
	res, err := r.db.Exec(`INSERT INTO card_blocks (card_id,seq,type,grade,payload) VALUES (?,?,?,?,?)`,
		cardID, seq, typ, g, payload)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// SeedSource 造一条溯源文献。
func (r *Repo) SeedSource(cardID int64, seq int16, citation, url string, peerReviewed ...bool) error {
	reviewed := true // 保留原演示种子的调用语义；新内容需显式声明证据类型。
	if len(peerReviewed) > 0 {
		reviewed = peerReviewed[0]
	}
	_, err := r.db.Exec(`INSERT INTO card_sources (card_id,seq,citation,url,peer_reviewed) VALUES (?,?,?,?,?)`,
		cardID, seq, citation, url, reviewed)
	return err
}

// SeedPollVotes 直接灌票，用于测试占比展示阈值。
func (r *Repo) SeedPollVotes(blockID int64, option string, n int64) error {
	_, err := r.db.Exec(`
		INSERT INTO poll_option_counters (block_id,option_key,votes) VALUES (?,?,?)
		ON CONFLICT(block_id,option_key) DO UPDATE SET votes = votes + ?`, blockID, option, n, n)
	return err
}

var _ = time.Now

// SetCardMeta 补充副主题与分级理由（种子数据用）。
func (r *Repo) SetCardMeta(cardNo int32, subTopic, rationale string) error {
	_, err := r.db.Exec(`UPDATE cards SET sub_topic=?, grade_rationale=? WHERE card_no=?`, subTopic, rationale, cardNo)
	return err
}
