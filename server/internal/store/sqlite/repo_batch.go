package sqlite

import (
	"context"
	"strings"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
	"github.com/afine907/zhihu-exploration-card/server/internal/store"
)

// 批量读实现（见 store/batch.go 的动机说明）。
//
// SQLite 没有数组参数，用 IN (?, ?, ...) 拼占位符；
// 单条语句的变量上限默认 999，因此按 500 分块，避免大量 id 触发
// "too many SQL variables"（今日页只有 20 个，分块只是兜底）。

const sqliteIDChunk = 500

func placeholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

func chunkIDs(ids []int64) [][]int64 {
	if len(ids) <= sqliteIDChunk {
		return [][]int64{ids}
	}
	var out [][]int64
	for i := 0; i < len(ids); i += sqliteIDChunk {
		end := i + sqliteIDChunk
		if end > len(ids) {
			end = len(ids)
		}
		out = append(out, ids[i:end])
	}
	return out
}

func int64Args(ids []int64) []any {
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	return args
}

func (r *Repo) GetCardsByIDs(ctx context.Context, ids []int64) (map[int64]*domain.Card, error) {
	out := make(map[int64]*domain.Card, len(ids))
	ids = store.UniqueIDs(ids)
	if len(ids) == 0 {
		return out, nil
	}
	for _, chunk := range chunkIDs(ids) {
		rows, err := r.db.QueryContext(ctx,
			`SELECT `+cardCols+` FROM cards WHERE id IN (`+placeholders(len(chunk))+`)`, int64Args(chunk)...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			c, err := r.scanCard(rows)
			if err != nil {
				rows.Close()
				return nil, err
			}
			out[c.ID] = c
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}
	return out, nil
}

func (r *Repo) BlocksByCardIDs(ctx context.Context, ids []int64) (map[int64][]domain.Block, error) {
	out := make(map[int64][]domain.Block, len(ids))
	ids = store.UniqueIDs(ids)
	if len(ids) == 0 {
		return out, nil
	}
	for _, chunk := range chunkIDs(ids) {
		rows, err := r.db.QueryContext(ctx,
			`SELECT id,card_id,seq,type,COALESCE(grade,''),payload FROM card_blocks
			  WHERE card_id IN (`+placeholders(len(chunk))+`) ORDER BY card_id, seq`, int64Args(chunk)...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var b domain.Block
			var g, payload string
			if err := rows.Scan(&b.ID, &b.CardID, &b.Seq, &b.Type, &g, &payload); err != nil {
				rows.Close()
				return nil, err
			}
			b.Grade = domain.Grade(g)
			b.Payload = []byte(payload)
			out[b.CardID] = append(out[b.CardID], b)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}
	return out, nil
}

func (r *Repo) IsDrawn(ctx context.Context, userID, cardID int64) (bool, error) {
	var n int
	err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM user_card_draws WHERE user_id=? AND card_id=?`, userID, cardID).Scan(&n)
	return n > 0, err
}

func (r *Repo) UserCardState(ctx context.Context, userID int64) (map[int64]store.UserCardState, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT card_id, 1 AS collected, 0 AS max_pct FROM user_card_collections WHERE user_id=?
		UNION ALL
		SELECT card_id, 0 AS collected, max_pct FROM reading_progress WHERE user_id=?`, userID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]store.UserCardState{}
	for rows.Next() {
		var cardID int64
		var collected int
		var maxPct int16
		if err := rows.Scan(&cardID, &collected, &maxPct); err != nil {
			return nil, err
		}
		st := out[cardID]
		st.Collected = st.Collected || collected != 0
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
	for _, chunk := range chunkIDs(blockIDs) {
		rows, err := r.db.QueryContext(ctx,
			`SELECT block_id, option_key, votes FROM poll_option_counters
			  WHERE block_id IN (`+placeholders(len(chunk))+`)`, int64Args(chunk)...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var blockID, votes int64
			var key string
			if err := rows.Scan(&blockID, &key, &votes); err != nil {
				rows.Close()
				return nil, err
			}
			m := out[blockID]
			if m == nil {
				m = map[string]int64{}
				out[blockID] = m
			}
			m[key] = votes
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}
	return out, nil
}

func (r *Repo) TrajectoryStats(ctx context.Context, userID int64) (store.TrajectoryStats, error) {
	stats := store.TrajectoryStats{GradeCount: map[domain.Grade]int{}}

	// SQLite 没有 FILTER 子句，用 SUM(CASE WHEN ...) 等价表达。
	if err := r.db.QueryRowContext(ctx, `
		SELECT COUNT(*),
		       COALESCE(SUM(CASE WHEN COALESCE(p.max_pct,0) >= ? THEN 1 ELSE 0 END), 0),
		       COUNT(DISTINCT CASE WHEN COALESCE(p.max_pct,0) >= ? THEN c.discipline END)
		  FROM user_card_draws d
		  JOIN cards c ON c.id = d.card_id
		  LEFT JOIN reading_progress p ON p.user_id = d.user_id AND p.card_id = d.card_id
		 WHERE d.user_id = ?`,
		domain.ProgressCompletedPct, domain.ProgressCompletedPct, userID).
		Scan(&stats.TotalDrawn, &stats.CardsRead, &stats.Disciplines); err != nil {
		return stats, err
	}

	rows, err := r.db.QueryContext(ctx,
		`SELECT DISTINCT biz_date FROM user_card_draws WHERE user_id=?`, userID)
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

	gradeRows, err := r.db.QueryContext(ctx, `
		SELECT c.grade, COUNT(*)
		  FROM user_card_draws d
		  JOIN cards c ON c.id = d.card_id
		  JOIN reading_progress p ON p.user_id = d.user_id AND p.card_id = d.card_id
		 WHERE d.user_id = ? AND p.max_pct >= ?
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
