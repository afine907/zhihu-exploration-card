package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
	"github.com/afine907/zhihu-exploration-card/server/internal/store"
)

// CuratorStore 的 SQLite 实现（单测与本地演示）。
// 语义与 PostgreSQL 实现保持一致，便于同一份流水线测试跑在两套适配器上。

func (r *Repo) Ping(ctx context.Context) error { return r.db.PingContext(ctx) }

func (r *Repo) StartRun(ctx context.Context, bizDate string, target int) (int64, error) {
	now := time.Now().UTC().Format(tsLayout)
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO generation_runs (biz_date, status, stage, target_count, started_at)
		VALUES (?, ?, 'collect', ?, ?)
		ON CONFLICT(biz_date) DO UPDATE SET
			status=excluded.status, stage=excluded.stage, target_count=excluded.target_count,
			started_at=excluded.started_at, finished_at=NULL, error=NULL`,
		bizDate, store.RunRunning, target, now)
	if err != nil {
		return 0, err
	}
	var id int64
	if err := r.db.QueryRowContext(ctx, `SELECT id FROM generation_runs WHERE biz_date=?`, bizDate).Scan(&id); err != nil {
		return 0, err
	}
	return id, nil
}

func (r *Repo) FinishRun(ctx context.Context, id int64, status, stage, errMsg string, c store.RunCounts) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE generation_runs SET status=?, stage=?, error=NULLIF(?,''), finished_at=?,
			target_count=?, produced_count=?, passed_count=?, pooled_count=?, recycled_count=?, quota_used=?
		WHERE id=?`,
		status, stage, errMsg, time.Now().UTC().Format(tsLayout),
		c.Target, c.Produced, c.Passed, c.Pooled, c.Recycled, c.QuotaUsed, id)
	return err
}

func (r *Repo) GetRun(ctx context.Context, bizDate string) (*store.Run, error) {
	var run store.Run
	var started string
	var finished sql.NullString
	err := r.db.QueryRowContext(ctx, `
		SELECT id, biz_date, status, stage, target_count, produced_count, passed_count,
		       pooled_count, recycled_count, COALESCE(error,''), started_at, finished_at
		  FROM generation_runs WHERE biz_date=?`, bizDate).
		Scan(&run.ID, &run.BizDate, &run.Status, &run.Stage, &run.Target, &run.Produced,
			&run.Passed, &run.Pooled, &run.Recycled, &run.Error, &started, &finished)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	run.StartedAt = parseTS(started)
	if finished.Valid {
		t := parseTS(finished.String)
		run.Finished = &t
	}
	return &run, nil
}

// TryLock SQLite 单进程使用，直接返回成功；release 是空操作。
func (r *Repo) TryLock(ctx context.Context, key string) (func(), bool, error) {
	return func() {}, true, nil
}

func (r *Repo) InsertEvidence(ctx context.Context, runID int64, ev []store.Evidence) ([]int64, error) {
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
		if _, err := r.db.ExecContext(ctx, `
			INSERT INTO evidence_items (run_id, provider, query, url, title, author, content_text, content_hash, fetched_at)
			VALUES (NULLIF(?,0), ?, NULLIF(?,''), ?, NULLIF(?,''), NULLIF(?,''), NULLIF(?,''), ?, ?)
			ON CONFLICT(content_hash) DO UPDATE SET title=excluded.title`,
			runID, e.Provider, e.Query, e.URL, e.Title, e.Author, e.ContentText, e.ContentHash,
			time.Now().UTC().Format(tsLayout)); err != nil {
			return ids, err
		}
		var id int64
		if err := r.db.QueryRowContext(ctx, `SELECT id FROM evidence_items WHERE content_hash=?`, e.ContentHash).Scan(&id); err != nil {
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
	out := make([]store.Evidence, 0, len(ids))
	for _, id := range ids {
		var e store.Evidence
		var fetched string
		err := r.db.QueryRowContext(ctx, `
			SELECT id, provider, COALESCE(query,''), url, COALESCE(title,''), COALESCE(author,''),
			       COALESCE(content_text,''), content_hash, fetched_at
			  FROM evidence_items WHERE id=?`, id).
			Scan(&e.ID, &e.Provider, &e.Query, &e.URL, &e.Title, &e.Author, &e.ContentText, &e.ContentHash, &fetched)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		e.FetchedAt = parseTS(fetched)
		out = append(out, e)
	}
	return out, nil
}

func (r *Repo) InsertGeneratedCard(ctx context.Context, c store.GenCard) (int64, error) {
	if c.ContentHash != "" {
		var exists bool
		if err := r.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM cards WHERE content_hash=?)`, c.ContentHash).Scan(&exists); err != nil {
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
	res, err := tx.ExecContext(ctx, `
		INSERT INTO cards (card_no, status, grade, discipline, sub_topic, title, summary, lead_text,
		                   reading_minutes, verifier, verified_at, grade_rationale, source_count,
		                   published_at, origin, priority, run_id, content_hash)
		VALUES (?,?,?,?,NULLIF(?,''),?,?,?,?,?,?,NULLIF(?,''),?,NULL,NULLIF(?,'manual'),1,NULLIF(?,0),NULLIF(?,''))`,
		cardNo, string(c.Status), string(c.Grade), c.Discipline, c.SubTopic, c.Title, c.Summary, c.Lead,
		c.ReadingMinutes, c.Verifier, c.VerifiedAt.Format("2006-01-02"), c.Rationale, c.SourceCount,
		c.Origin, c.RunID, c.ContentHash)
	if err != nil {
		if isUniqueErr(err) {
			return 0, store.ErrDuplicateCardNo
		}
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	for _, b := range c.Blocks {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO card_blocks (card_id, seq, type, grade, payload)
			VALUES (?,?,?,NULLIF(?,''),?)`, id, b.Seq, b.Type, b.Grade, string(b.Payload)); err != nil {
			return 0, err
		}
	}
	for _, s := range c.Sources {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO card_sources (card_id, seq, citation, url, peer_reviewed)
			VALUES (?,?,?,NULLIF(?,''),?)`, id, s.Seq, s.Citation, s.URL, boolInt(s.PeerReviewed)); err != nil {
			return 0, err
		}
	}
	for _, evID := range c.EvidenceIDs {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO card_evidence (card_id, evidence_id) VALUES (?,?)
			ON CONFLICT DO NOTHING`, id, evID); err != nil {
			return 0, err
		}
	}
	return id, tx.Commit()
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (r *Repo) RunCardIDs(ctx context.Context, runID int64) ([]int64, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id FROM cards WHERE run_id=? AND status=? ORDER BY id`,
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
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM daily_pool WHERE biz_date=?`, bizDate).Scan(&n); err != nil {
			return 0, err
		}
		if n > 0 {
			return 0, store.ErrPoolExists
		}
	} else if _, err := tx.ExecContext(ctx, `DELETE FROM daily_pool WHERE biz_date=?`, bizDate); err != nil {
		return 0, err
	}

	now := time.Now().UTC().Format(tsLayout)
	for i, cardID := range cardIDs {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO daily_pool (biz_date, seq, card_id, locked_by, created_at)
			VALUES (?,?,?,NULL,?)`, bizDate, int16(i+1), cardID, now); err != nil {
			if isUniqueErr(err) {
				return 0, store.ErrDuplicatePoolSeq
			}
			return 0, err
		}
	}
	for _, cardID := range freshIDs {
		if _, err := tx.ExecContext(ctx, `UPDATE cards SET status=? WHERE id=? AND status<>?`,
			string(domain.CardScheduled), cardID, string(domain.CardScheduled)); err != nil {
			return 0, err
		}
	}
	return len(cardIDs), tx.Commit()
}

func (r *Repo) PublishPoolAt(ctx context.Context, bizDate string, at time.Time) (int, error) {
	res, err := r.db.ExecContext(ctx, `
		UPDATE cards SET status=?, published_at=COALESCE(published_at, ?)
		 WHERE status=?
		   AND id IN (SELECT card_id FROM daily_pool WHERE biz_date=?)`,
		string(domain.CardPublished), at.UTC().Format(tsLayout), string(domain.CardScheduled), bizDate)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

func (r *Repo) PoolCardIDs(ctx context.Context, bizDate string) ([]int64, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT card_id FROM daily_pool WHERE biz_date=? ORDER BY seq`, bizDate)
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
		 WHERE c.priority = 0 AND c.status = ?
		 ORDER BY COALESCE(p.last_date, '1970-01-01') ASC, c.card_no
		 LIMIT ?`, string(domain.CardPublished), limit)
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
	// SQLite 的日期用 YYYY-MM-DD 文本存储，date() 的修饰符可直接做减法。
	rows, err := r.db.QueryContext(ctx, `
		SELECT c.id FROM cards c
		 WHERE c.status=?
		   AND NOT EXISTS (
		     SELECT 1 FROM daily_pool p
		      WHERE p.card_id=c.id AND p.biz_date > date(?, ?)
		   )
		 ORDER BY c.published_at ASC, c.id
		 LIMIT ?`,
		string(domain.CardPublished), targetDate.Format("2006-01-02"), "-"+itoa(cooldownDays)+" days", limit)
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

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

var _ store.CuratorStore = (*Repo)(nil)
