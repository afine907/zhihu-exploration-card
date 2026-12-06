package postgres

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
	"github.com/afine907/zhihu-exploration-card/server/internal/store"
)

// CuratorStore 的 PostgreSQL 实现。API 不依赖这些方法，
// 因而内容生产可以独立发布、独立回滚。

func (r *Repo) StartRun(ctx context.Context, bizDate string, target int) (int64, error) {
	var id int64
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO generation_runs (biz_date, status, stage, target_count)
		VALUES ($1::date, $2, 'collect', $3)
		ON CONFLICT (biz_date) DO UPDATE
		   SET status=$2, stage='collect', target_count=$3,
		       started_at=now(), finished_at=NULL, error=NULL
		RETURNING id`, bizDate, store.RunRunning, target).Scan(&id)
	return id, err
}

func (r *Repo) FinishRun(ctx context.Context, id int64, status, stage, errMsg string, c store.RunCounts) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE generation_runs
		   SET status=$2, stage=$3, error=NULLIF($4,''), finished_at=now(),
		       target_count=$5, produced_count=$6, passed_count=$7,
		       pooled_count=$8, recycled_count=$9, quota_used=$10
		 WHERE id=$1`, id, status, stage, errMsg, c.Target, c.Produced, c.Passed, c.Pooled, c.Recycled, c.QuotaUsed)
	return err
}

func (r *Repo) GetRun(ctx context.Context, bizDate string) (*store.Run, error) {
	var run store.Run
	var finished sql.NullTime
	err := r.db.QueryRowContext(ctx, `
		SELECT id, biz_date::text, status, stage, target_count, produced_count,
		       passed_count, pooled_count, recycled_count, COALESCE(error,''),
		       started_at, finished_at
		  FROM generation_runs WHERE biz_date=$1::date`, bizDate).
		Scan(&run.ID, &run.BizDate, &run.Status, &run.Stage, &run.Target, &run.Produced,
			&run.Passed, &run.Pooled, &run.Recycled, &run.Error, &run.StartedAt, &finished)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if finished.Valid {
		run.Finished = &finished.Time
	}
	return &run, nil
}

// TryLock 用独占连接持有 advisory lock；release 必须在同一连接上解锁。
func (r *Repo) TryLock(ctx context.Context, key string) (func(), bool, error) {
	conn, err := r.db.Conn(ctx)
	if err != nil {
		return nil, false, err
	}
	var ok bool
	if err := conn.QueryRowContext(ctx, `SELECT pg_try_advisory_lock(hashtext($1))`, key).Scan(&ok); err != nil {
		_ = conn.Close()
		return nil, false, err
	}
	if !ok {
		_ = conn.Close()
		return nil, false, nil
	}
	release := func() {
		_, _ = conn.ExecContext(context.Background(), `SELECT pg_advisory_unlock(hashtext($1))`, key)
		_ = conn.Close()
	}
	return release, true, nil
}

func (r *Repo) InsertEvidence(ctx context.Context, runID int64, ev []store.Evidence) ([]int64, error) {
	// 同一批里按 content_hash 去重，保证返回值与去重后的证据一一对应。
	unique := make([]store.Evidence, 0, len(ev))
	seen := map[string]bool{}
	for _, e := range ev {
		if e.ContentHash == "" || seen[e.ContentHash] {
			continue
		}
		seen[e.ContentHash] = true
		unique = append(unique, e)
	}
	ids := make([]int64, 0, len(unique))
	for _, e := range unique {
		var id int64
		err := r.db.QueryRowContext(ctx, `
			INSERT INTO evidence_items (run_id, provider, query, url, title, author, content_text, content_hash)
			VALUES (NULLIF($1,0), $2, NULLIF($3,''), $4, NULLIF($5,''), NULLIF($6,''), NULLIF($7,''), $8)
			ON CONFLICT (content_hash) DO UPDATE SET title=EXCLUDED.title
			RETURNING id`,
			runID, e.Provider, e.Query, e.URL, e.Title, e.Author, e.ContentText, e.ContentHash).Scan(&id)
		if err != nil {
			return ids, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func (r *Repo) EvidenceByIDs(ctx context.Context, ids []int64) ([]store.Evidence, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, provider, COALESCE(query,''), url, COALESCE(title,''), COALESCE(author,''),
		       COALESCE(content_text,''), content_hash, fetched_at
		  FROM evidence_items WHERE id = ANY($1) ORDER BY id`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []store.Evidence
	for rows.Next() {
		var e store.Evidence
		if err := rows.Scan(&e.ID, &e.Provider, &e.Query, &e.URL, &e.Title, &e.Author,
			&e.ContentText, &e.ContentHash, &e.FetchedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (r *Repo) InsertGeneratedCard(ctx context.Context, c store.GenCard) (int64, error) {
	// 先在事务外做内容去重：唯一冲突后事务已 abort，不能再查。
	if c.ContentHash != "" {
		var exists bool
		if err := r.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM cards WHERE content_hash=$1)`, c.ContentHash).Scan(&exists); err != nil {
			return 0, err
		}
		if exists {
			return 0, store.ErrDuplicateContent
		}
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	cardNo := c.CardNo
	if cardNo == 0 {
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(card_no),0)+1 FROM cards`).Scan(&cardNo); err != nil {
			return 0, err
		}
		if cardNo < store.MinGeneratedCardNo {
			cardNo = store.MinGeneratedCardNo
		}
	}
	var id int64
	err = tx.QueryRowContext(ctx, `
		INSERT INTO cards (card_no, status, grade, discipline, sub_topic, title, summary, lead_text,
		                   reading_minutes, verifier, verified_at, grade_rationale, source_count,
		                   origin, priority, run_id, content_hash)
		VALUES ($1,$2,$3,$4,NULLIF($5,''),$6,$7,$8,$9,$10,$11::date,NULLIF($12,''),$13,$14,1,NULLIF($15,0),NULLIF($16,''))
		RETURNING id`,
		cardNo, string(c.Status), string(c.Grade), c.Discipline, c.SubTopic, c.Title, c.Summary, c.Lead,
		c.ReadingMinutes, c.Verifier, c.VerifiedAt.Format("2006-01-02"), c.Rationale, c.SourceCount,
		c.Origin, c.RunID, c.ContentHash).Scan(&id)
	if err != nil {
		if isUniqueErr(err) {
			return 0, store.ErrDuplicateCardNo
		}
		return 0, err
	}
	for _, b := range c.Blocks {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO card_blocks (card_id, seq, type, grade, payload)
			VALUES ($1,$2,$3,NULLIF($4,''),$5::jsonb)`, id, b.Seq, b.Type, b.Grade, string(b.Payload)); err != nil {
			return 0, err
		}
	}
	for _, s := range c.Sources {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO card_sources (card_id, seq, citation, url, peer_reviewed)
			VALUES ($1,$2,$3,NULLIF($4,''),$5)`, id, s.Seq, s.Citation, s.URL, s.PeerReviewed); err != nil {
			return 0, err
		}
	}
	for _, evID := range c.EvidenceIDs {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO card_evidence (card_id, evidence_id) VALUES ($1,$2)
			ON CONFLICT DO NOTHING`, id, evID); err != nil {
			return 0, err
		}
	}
	return id, tx.Commit()
}

func (r *Repo) RunCardIDs(ctx context.Context, runID int64) ([]int64, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id FROM cards WHERE run_id=$1 AND status=$2 ORDER BY id`,
		runID, string(domain.CardApproved))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (r *Repo) ReplaceDailyPool(ctx context.Context, bizDate string, freshIDs, cardIDs []int64, force bool) (int, error) {
	if len(cardIDs) == 0 {
		return 0, nil
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	if !force {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM daily_pool WHERE biz_date=$1::date`, bizDate).Scan(&n); err != nil {
			return 0, err
		}
		if n > 0 {
			return 0, store.ErrPoolExists
		}
	} else if _, err := tx.ExecContext(ctx, `DELETE FROM daily_pool WHERE biz_date=$1::date`, bizDate); err != nil {
		return 0, err
	}

	for i, cardID := range cardIDs {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO daily_pool (biz_date, seq, card_id, locked_by)
			VALUES ($1::date, $2, $3, NULL)`, bizDate, int16(i+1), cardID); err != nil {
			if isUniqueErr(err) {
				return 0, store.ErrDuplicatePoolSeq
			}
			return 0, err
		}
	}
	for _, cardID := range freshIDs {
		if _, err := tx.ExecContext(ctx, `UPDATE cards SET status=$1 WHERE id=$2 AND status<>$1`,
			string(domain.CardScheduled), cardID); err != nil {
			return 0, err
		}
	}
	return len(cardIDs), tx.Commit()
}

func (r *Repo) PublishPoolAt(ctx context.Context, bizDate string, at time.Time) (int, error) {
	res, err := r.db.ExecContext(ctx, `
		UPDATE cards SET status=$1, published_at=COALESCE(published_at, $2)
		 WHERE status=$3
		   AND id IN (SELECT card_id FROM daily_pool WHERE biz_date=$4::date)`,
		string(domain.CardPublished), at, string(domain.CardScheduled), bizDate)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

func (r *Repo) PoolCardIDs(ctx context.Context, bizDate string) ([]int64, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT card_id FROM daily_pool WHERE biz_date=$1::date ORDER BY seq`, bizDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (r *Repo) PresetCandidateIDs(ctx context.Context, limit int) ([]int64, error) {
	if limit <= 0 {
		return nil, nil
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT c.id
		  FROM cards c
		  LEFT JOIN (SELECT card_id, MAX(biz_date) AS last_date FROM daily_pool GROUP BY card_id) p
		    ON p.card_id = c.id
		 WHERE c.priority = 0 AND c.status = $1
		 ORDER BY COALESCE(p.last_date, DATE '1970-01-01') ASC, c.card_no
		 LIMIT $2`, string(domain.CardPublished), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (r *Repo) RecycleCandidateIDs(ctx context.Context, targetDate time.Time, cooldownDays, limit int) ([]int64, error) {
	if limit <= 0 {
		return nil, nil
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT c.id FROM cards c
		 WHERE c.status=$1
		   AND NOT EXISTS (
		     SELECT 1 FROM daily_pool p
		      WHERE p.card_id=c.id AND p.biz_date > ($2::date - $3::int)
		   )
		 ORDER BY c.published_at ASC NULLS LAST, c.id
		 LIMIT $4`, string(domain.CardPublished), targetDate.Format("2006-01-02"), cooldownDays, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

var _ store.CuratorStore = (*Repo)(nil)
