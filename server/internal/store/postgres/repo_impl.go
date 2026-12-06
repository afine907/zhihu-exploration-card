package postgres

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
	"github.com/afine907/zhihu-exploration-card/server/internal/store"
)

// 查询约定：
//   - 所有日期列在 SELECT 中用 ::text 取出，保证扫描进 string 且格式与 SQLite 一致（YYYY-MM-DD）。
//   - 时间戳列直接扫描进 time.Time。
//   - 占位符用 $1..$n；唯一冲突统一映射成 store 层错误，服务层语义不变。

// ---------- 用户 ----------

func (r *Repo) CreateGuest(ctx context.Context, deviceID string) (*domain.User, error) {
	// ON CONFLICT 作用在部分唯一索引上，需要写出索引谓词才能命中。
	var id int64
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO users (is_guest, device_id, nickname)
		VALUES (TRUE, $1, '访客读者')
		ON CONFLICT (device_id) WHERE device_id IS NOT NULL AND is_guest
		DO UPDATE SET device_id = EXCLUDED.device_id
		RETURNING id`, deviceID).Scan(&id)
	if err != nil {
		return nil, err
	}
	return r.GetUser(ctx, id)
}

func (r *Repo) GetUser(ctx context.Context, id int64) (*domain.User, error) {
	return r.scanUser(r.db.QueryRowContext(ctx, `
		SELECT id, is_guest, COALESCE(device_id,''), COALESCE(zhihu_open_id,''),
		       nickname, COALESCE(avatar_url,''), merged_into
		  FROM users WHERE id=$1`, id))
}

func (r *Repo) GetUserByZhihuOpenID(ctx context.Context, openID string) (*domain.User, error) {
	return r.scanUser(r.db.QueryRowContext(ctx, `
		SELECT id, is_guest, COALESCE(device_id,''), COALESCE(zhihu_open_id,''),
		       nickname, COALESCE(avatar_url,''), merged_into
		  FROM users WHERE zhihu_open_id=$1`, openID))
}

func (r *Repo) CreateZhihuUser(ctx context.Context, openID, nickname, avatar string) (*domain.User, error) {
	if nickname == "" {
		nickname = "知乎探索者"
	}
	var id int64
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO users (is_guest, zhihu_open_id, nickname, avatar_url)
		VALUES (FALSE, $1, $2, NULLIF($3,''))
		ON CONFLICT (zhihu_open_id) WHERE zhihu_open_id IS NOT NULL
		DO UPDATE SET zhihu_open_id = EXCLUDED.zhihu_open_id
		RETURNING id`, openID, nickname, avatar).Scan(&id)
	if err != nil {
		return nil, err
	}
	return r.GetUser(ctx, id)
}

func (r *Repo) MarkMerged(ctx context.Context, guestID, realID int64) error {
	_, err := r.db.ExecContext(ctx, `UPDATE users SET merged_into=$1 WHERE id=$2`, realID, guestID)
	return err
}

type rowScanner interface{ Scan(dest ...any) error }

func (r *Repo) scanUser(row rowScanner) (*domain.User, error) {
	var u domain.User
	var merged sql.NullInt64
	err := row.Scan(&u.ID, &u.IsGuest, &u.DeviceID, &u.ZhihuOpenID, &u.Nickname, &u.AvatarURL, &merged)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrUnauthenticated
		}
		return nil, err
	}
	if merged.Valid {
		v := merged.Int64
		u.MergedInto = &v
	}
	return &u, nil
}

// ---------- 候选池 ----------

func (r *Repo) PutPoolEntry(ctx context.Context, bizDate string, seq int16, cardID int64, lockedBy int64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO daily_pool (biz_date, seq, card_id, locked_by)
		VALUES ($1::date, $2, $3, NULLIF($4,0))`, bizDate, seq, cardID, lockedBy); err != nil {
		if isUniqueErr(err) {
			return store.ErrDuplicatePoolSeq
		}
		return err
	}
	// 入池即置 scheduled：发布由 PublishPool 统一做日切。
	if _, err := tx.ExecContext(ctx, `UPDATE cards SET status=$1 WHERE id=$2`,
		string(domain.CardScheduled), cardID); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *Repo) PublishPool(ctx context.Context, bizDate string) (int, error) {
	res, err := r.db.ExecContext(ctx, `
		UPDATE cards SET status=$1, published_at=COALESCE(published_at, now())
		 WHERE status=$2 AND id IN (SELECT card_id FROM daily_pool WHERE biz_date=$3::date)`,
		string(domain.CardPublished), string(domain.CardScheduled), bizDate)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

func (r *Repo) DailyPool(ctx context.Context, bizDate string) ([]domain.PoolEntry, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT p.biz_date::text, p.seq, p.card_id, c.priority
		  FROM daily_pool p
		  JOIN cards c ON c.id = p.card_id AND c.status = $1
		 WHERE p.biz_date = (SELECT MAX(biz_date) FROM daily_pool WHERE biz_date <= $2::date)
		 ORDER BY p.seq`, string(domain.CardPublished), bizDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.PoolEntry
	for rows.Next() {
		var e domain.PoolEntry
		if err := rows.Scan(&e.BizDate, &e.Seq, &e.CardID, &e.Priority); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ---------- 抽卡 ----------

func (r *Repo) InsertDraw(ctx context.Context, userID int64, bizDate string, cardID int64, seq int16, at time.Time, client string) (*domain.Draw, error) {
	var id int64
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO user_card_draws (user_id, biz_date, card_id, pool_seq, drawn_at, client)
		VALUES ($1, $2::date, $3, $4, $5, NULLIF($6,''))
		RETURNING id`, userID, bizDate, cardID, seq, at.UTC(), client).Scan(&id)
	if err != nil {
		if isUniqueErr(err) {
			return nil, store.ErrDuplicateDraw
		}
		return nil, err
	}
	return &domain.Draw{ID: id, UserID: userID, BizDate: bizDate, CardID: cardID, PoolSeq: seq, DrawnAt: at, Client: client}, nil
}

func (r *Repo) UserDrawsByDate(ctx context.Context, userID int64, bizDate string) ([]domain.Draw, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, user_id, biz_date::text, card_id, pool_seq, drawn_at, COALESCE(client,'')
		  FROM user_card_draws
		 WHERE user_id=$1 AND biz_date=$2::date
		 ORDER BY drawn_at, id`, userID, bizDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanDraws(rows)
}

func (r *Repo) UserDrawsPaged(ctx context.Context, userID int64, beforeID int64, limit int) ([]domain.Draw, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, user_id, biz_date::text, card_id, pool_seq, drawn_at, COALESCE(client,'')
		  FROM user_card_draws
		 WHERE user_id=$1 AND ($2=0 OR id < $2)
		 ORDER BY id DESC LIMIT $3`, userID, beforeID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanDraws(rows)
}

func scanDraws(rows *sql.Rows) ([]domain.Draw, error) {
	var out []domain.Draw
	for rows.Next() {
		var d domain.Draw
		if err := rows.Scan(&d.ID, &d.UserID, &d.BizDate, &d.CardID, &d.PoolSeq, &d.DrawnAt, &d.Client); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (r *Repo) DrawedCardIDs(ctx context.Context, userID int64) (map[int64]bool, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT card_id FROM user_card_draws WHERE user_id=$1`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		m[id] = true
	}
	return m, rows.Err()
}

// ---------- 卡 ----------

const cardCols = `id, card_no, status, grade, discipline, COALESCE(sub_topic,''), title, summary, lead_text,
	reading_minutes, verifier, verified_at::text, COALESCE(grade_rationale,''), source_count, published_at`

func (r *Repo) scanCard(row rowScanner) (*domain.Card, error) {
	var c domain.Card
	var status, grade, at string
	var pub sql.NullTime
	err := row.Scan(&c.ID, &c.CardNo, &status, &grade, &c.Discipline, &c.SubTopic, &c.Title, &c.Summary,
		&c.LeadText, &c.ReadingMinutes, &c.Verifier, &at, &c.GradeRationale, &c.SourceCount, &pub)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrCardNotFound
		}
		return nil, err
	}
	c.Status = domain.CardStatus(status)
	c.Grade = domain.Grade(grade)
	if t, e := time.Parse("2006-01-02", at); e == nil {
		c.VerifiedAt = t
	}
	if pub.Valid {
		t := pub.Time
		c.PublishedAt = &t
	}
	return &c, nil
}

func (r *Repo) GetCard(ctx context.Context, cardNo int32) (*domain.Card, error) {
	return r.scanCard(r.db.QueryRowContext(ctx, `SELECT `+cardCols+` FROM cards WHERE card_no=$1`, cardNo))
}

func (r *Repo) GetCardByID(ctx context.Context, id int64) (*domain.Card, error) {
	return r.scanCard(r.db.QueryRowContext(ctx, `SELECT `+cardCols+` FROM cards WHERE id=$1`, id))
}

func (r *Repo) CardBlocks(ctx context.Context, cardID int64) ([]domain.Block, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, card_id, seq, type, COALESCE(grade,''), payload::text
		  FROM card_blocks WHERE card_id=$1 ORDER BY seq`, cardID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Block
	for rows.Next() {
		var b domain.Block
		var g, payload string
		if err := rows.Scan(&b.ID, &b.CardID, &b.Seq, &b.Type, &g, &payload); err != nil {
			return nil, err
		}
		b.Grade = domain.Grade(g)
		b.Payload = []byte(payload)
		out = append(out, b)
	}
	return out, rows.Err()
}

func (r *Repo) CardSources(ctx context.Context, cardID int64) ([]domain.Source, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, card_id, seq, citation, COALESCE(url,''), peer_reviewed
		  FROM card_sources WHERE card_id=$1 ORDER BY seq`, cardID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Source
	for rows.Next() {
		var s domain.Source
		if err := rows.Scan(&s.ID, &s.CardID, &s.Seq, &s.Citation, &s.URL, &s.PeerReviewed); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *Repo) PublishedCards(ctx context.Context, grades []domain.Grade, afterCardNo int32, limit int) ([]domain.Card, error) {
	// 用数组参数代替拼接 IN 列表：避免占位符下标错位。
	glist := make([]string, 0, len(grades))
	for _, g := range grades {
		glist = append(glist, string(g))
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT `+cardCols+`
		  FROM cards
		 WHERE status=$1
		   AND (published_at IS NULL OR published_at <= now())
		   AND card_no < $2
		   AND (cardinality($3::text[]) = 0 OR grade = ANY($3::text[]))
		 ORDER BY card_no DESC
		 LIMIT $4`, string(domain.CardPublished), orMax(afterCardNo), glist, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Card
	for rows.Next() {
		c, err := r.scanCard(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	return out, rows.Err()
}

func orMax(n int32) int32 {
	if n <= 0 {
		return 1 << 30
	}
	return n
}

func (r *Repo) GradeFacets(ctx context.Context) (map[domain.Grade]int, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT grade, COUNT(*) FROM cards
		  WHERE status=$1 AND (published_at IS NULL OR published_at <= now())
		  GROUP BY grade`, string(domain.CardPublished))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[domain.Grade]int{}
	for rows.Next() {
		var g string
		var n int
		if err := rows.Scan(&g, &n); err != nil {
			return nil, err
		}
		m[domain.Grade(g)] = n
	}
	return m, rows.Err()
}

func (r *Repo) IsCardPooled(ctx context.Context, cardID int64) (bool, error) {
	var exists bool
	err := r.db.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM daily_pool WHERE card_id=$1)`, cardID).Scan(&exists)
	if err != nil {
		return false, err
	}
	return exists, nil
}

func (r *Repo) BlockPayload(ctx context.Context, blockID int64) ([]byte, error) {
	var payload string
	err := r.db.QueryRowContext(ctx, `SELECT payload::text FROM card_blocks WHERE id=$1`, blockID).Scan(&payload)
	if err != nil {
		return nil, err
	}
	return []byte(payload), nil
}

// ---------- 投票 ----------

func (r *Repo) InsertPoll(ctx context.Context, p domain.Poll) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO user_card_polls (user_id, card_id, block_id, option_key, voted_at)
		VALUES ($1, $2, $3, $4, now())`, p.UserID, 0, p.BlockID, p.OptionKey)
	if err != nil {
		if isUniqueErr(err) {
			return store.ErrDuplicateVote
		}
		return err
	}
	return nil
}

func (r *Repo) GetPoll(ctx context.Context, userID, blockID int64) (*domain.Poll, error) {
	var p domain.Poll
	err := r.db.QueryRowContext(ctx, `
		SELECT user_id, block_id, option_key, voted_at
		  FROM user_card_polls WHERE user_id=$1 AND block_id=$2`, userID, blockID).
		Scan(&p.UserID, &p.BlockID, &p.OptionKey, &p.VotedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *Repo) IncrPollCounter(ctx context.Context, blockID int64, option string) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO poll_option_counters (block_id, option_key, votes) VALUES ($1, $2, 1)
		ON CONFLICT (block_id, option_key) DO UPDATE SET votes = poll_option_counters.votes + 1`,
		blockID, option)
	return err
}

func (r *Repo) PollCounters(ctx context.Context, blockID int64) (map[string]int64, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT option_key, votes FROM poll_option_counters WHERE block_id=$1`, blockID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[string]int64{}
	for rows.Next() {
		var k string
		var v int64
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		m[k] = v
	}
	return m, rows.Err()
}
