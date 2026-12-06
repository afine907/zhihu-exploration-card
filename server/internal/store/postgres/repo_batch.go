package postgres

import (
	"context"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
	"github.com/afine907/zhihu-exploration-card/server/internal/store"
)

// 批量读实现（见 store/batch.go 的动机说明）。
//
// 查询约定与 repo_impl.go 一致：日期列 ::text 取出，占位符 $1..$n。
// pgx 的 stdlib 驱动支持把 []int64 直接编码成 bigint[]，因此批量条件统一写 ANY($1)。

func (r *Repo) GetCardsByIDs(ctx context.Context, ids []int64) (map[int64]*domain.Card, error) {
	out := make(map[int64]*domain.Card, len(ids))
	ids = store.UniqueIDs(ids)
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := r.db.QueryContext(ctx, `SELECT `+cardCols+` FROM cards WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		c, err := r.scanCard(rows)
		if err != nil {
			return nil, err
		}
		out[c.ID] = c
	}
	return out, rows.Err()
}

func (r *Repo) BlocksByCardIDs(ctx context.Context, ids []int64) (map[int64][]domain.Block, error) {
	out := make(map[int64][]domain.Block, len(ids))
	ids = store.UniqueIDs(ids)
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, card_id, seq, type, COALESCE(grade,''), payload::text
		  FROM card_blocks
		 WHERE card_id = ANY($1)
		 ORDER BY card_id, seq`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var b domain.Block
		var g, payload string
		if err := rows.Scan(&b.ID, &b.CardID, &b.Seq, &b.Type, &g, &payload); err != nil {
			return nil, err
		}
		b.Grade = domain.Grade(g)
		b.Payload = []byte(payload)
		out[b.CardID] = append(out[b.CardID], b)
	}
	return out, rows.Err()
}

func (r *Repo) IsDrawn(ctx context.Context, userID, cardID int64) (bool, error) {
	var ok bool
	err := r.db.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM user_card_draws WHERE user_id=$1 AND card_id=$2)`,
		userID, cardID).Scan(&ok)
	return ok, err
}

func (r *Repo) UserCardState(ctx context.Context, userID int64) (map[int64]store.UserCardState, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT card_id, TRUE, 0::smallint FROM user_card_collections WHERE user_id=$1
		UNION ALL
		SELECT card_id, FALSE, max_pct FROM reading_progress WHERE user_id=$1`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]store.UserCardState{}
	for rows.Next() {
		var cardID int64
		var collected bool
		var maxPct int16
		if err := rows.Scan(&cardID, &collected, &maxPct); err != nil {
			return nil, err
		}
		st := out[cardID]
		st.Collected = st.Collected || collected
		if maxPct > st.MaxPct {
			st.MaxPct = maxPct
		}
		out[cardID] = st
	}
	return out, rows.Err()
}

func (r *Repo) PollCountersByBlockIDs(ctx context.Context, blockIDs []int64) (map[int64]map[string]int64, error) {
	out := make(map[int64]map[string]int64, len(blockIDs))
	blockIDs = store.UniqueIDs(blockIDs)
	if len(blockIDs) == 0 {
		return out, nil
	}
	rows, err := r.db.QueryContext(ctx,
		`SELECT block_id, option_key, votes FROM poll_option_counters WHERE block_id = ANY($1)`, blockIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var blockID, votes int64
		var key string
		if err := rows.Scan(&blockID, &key, &votes); err != nil {
			return nil, err
		}
		m := out[blockID]
		if m == nil {
			m = map[string]int64{}
			out[blockID] = m
		}
		m[key] = votes
	}
	return out, rows.Err()
}

func (r *Repo) TrajectoryStats(ctx context.Context, userID int64) (store.TrajectoryStats, error) {
	stats := store.TrajectoryStats{GradeCount: map[domain.Grade]int{}}

	// 1) 总抽卡数 / 读完数 / 学科数（学科只统计读完的卡，与旧口径一致）
	if err := r.db.QueryRowContext(ctx, `
		SELECT COUNT(*),
		       COUNT(*) FILTER (WHERE COALESCE(p.max_pct, 0) >= $2),
		       COUNT(DISTINCT c.discipline) FILTER (WHERE COALESCE(p.max_pct, 0) >= $2)
		  FROM user_card_draws d
		  JOIN cards c ON c.id = d.card_id
		  LEFT JOIN reading_progress p ON p.user_id = d.user_id AND p.card_id = d.card_id
		 WHERE d.user_id = $1`,
		userID, domain.ProgressCompletedPct).Scan(&stats.TotalDrawn, &stats.CardsRead, &stats.Disciplines); err != nil {
		return stats, err
	}

	// 2) 去重后的抽卡日期（连续天数在服务层推算）
	rows, err := r.db.QueryContext(ctx,
		`SELECT biz_date::text FROM user_card_draws WHERE user_id=$1 GROUP BY biz_date`, userID)
	if err != nil {
		return stats, err
	}
	defer rows.Close()
	for rows.Next() {
		var day string
		if err := rows.Scan(&day); err != nil {
			return stats, err
		}
		stats.Days = append(stats.Days, day)
	}
	if err := rows.Err(); err != nil {
		return stats, err
	}

	// 3) 已读完卡的等级分布
	gradeRows, err := r.db.QueryContext(ctx, `
		SELECT c.grade, COUNT(*)
		  FROM user_card_draws d
		  JOIN cards c ON c.id = d.card_id
		  JOIN reading_progress p ON p.user_id = d.user_id AND p.card_id = d.card_id
		 WHERE d.user_id = $1 AND p.max_pct >= $2
		 GROUP BY c.grade`, userID, domain.ProgressCompletedPct)
	if err != nil {
		return stats, err
	}
	defer gradeRows.Close()
	for gradeRows.Next() {
		var grade string
		var n int
		if err := gradeRows.Scan(&grade, &n); err != nil {
			return stats, err
		}
		stats.GradeCount[domain.Grade(grade)] = n
	}
	return stats, gradeRows.Err()
}
