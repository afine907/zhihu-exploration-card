package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
	"github.com/afine907/zhihu-exploration-card/server/internal/store"
)

const tsLayout = time.RFC3339Nano

func parseTS(s string) time.Time {
	t, err := time.Parse(tsLayout, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

// ---------- 用户 ----------

func (r *Repo) CreateGuest(ctx context.Context, deviceID string) (*domain.User, error) {
	now := time.Now().UTC().Format(tsLayout)
	res, err := r.db.ExecContext(ctx,
		`INSERT INTO users (is_guest, device_id, nickname, created_at) VALUES (1,?,?,?)`,
		deviceID, "访客读者", now)
	if err != nil {
		// device_id 唯一：同一设备重复开游客会话时复用已有账号（幂等）
		if isUniqueErr(err) {
			return r.guestByDevice(ctx, deviceID)
		}
		return nil, err
	}
	id, _ := res.LastInsertId()
	return r.GetUser(ctx, id)
}

func (r *Repo) guestByDevice(ctx context.Context, deviceID string) (*domain.User, error) {
	return r.scanUser(r.db.QueryRowContext(ctx,
		`SELECT id,is_guest,COALESCE(device_id,''),COALESCE(zhihu_open_id,''),nickname,COALESCE(avatar_url,''),merged_into
		   FROM users WHERE device_id=?`, deviceID))
}

func (r *Repo) GetUser(ctx context.Context, id int64) (*domain.User, error) {
	return r.scanUser(r.db.QueryRowContext(ctx,
		`SELECT id,is_guest,COALESCE(device_id,''),COALESCE(zhihu_open_id,''),nickname,COALESCE(avatar_url,''),merged_into
		   FROM users WHERE id=?`, id))
}

func (r *Repo) GetUserByZhihuOpenID(ctx context.Context, openID string) (*domain.User, error) {
	return r.scanUser(r.db.QueryRowContext(ctx,
		`SELECT id,is_guest,COALESCE(device_id,''),COALESCE(zhihu_open_id,''),nickname,COALESCE(avatar_url,''),merged_into
		   FROM users WHERE zhihu_open_id=?`, openID))
}

func (r *Repo) CreateZhihuUser(ctx context.Context, openID, nickname, avatar string) (*domain.User, error) {
	now := time.Now().UTC().Format(tsLayout)
	if nickname == "" {
		nickname = "知乎探索者"
	}
	res, err := r.db.ExecContext(ctx,
		`INSERT INTO users (is_guest, zhihu_open_id, nickname, avatar_url, created_at) VALUES (0,?,?,?,?)`,
		openID, nickname, avatar, now)
	if err != nil {
		if isUniqueErr(err) {
			return r.GetUserByZhihuOpenID(ctx, openID)
		}
		return nil, err
	}
	id, _ := res.LastInsertId()
	return r.GetUser(ctx, id)
}

func (r *Repo) MarkMerged(ctx context.Context, guestID, realID int64) error {
	_, err := r.db.ExecContext(ctx, `UPDATE users SET merged_into=? WHERE id=?`, realID, guestID)
	return err
}

type rowScanner interface{ Scan(dest ...any) error }

func (r *Repo) scanUser(row rowScanner) (*domain.User, error) {
	var u domain.User
	var isGuest int
	var merged sql.NullInt64
	err := row.Scan(&u.ID, &isGuest, &u.DeviceID, &u.ZhihuOpenID, &u.Nickname, &u.AvatarURL, &merged)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, domain.ErrUnauthenticated
		}
		return nil, err
	}
	u.IsGuest = isGuest == 1
	if merged.Valid {
		v := merged.Int64
		u.MergedInto = &v
	}
	return &u, nil
}

// ---------- 候选池 ----------

func (r *Repo) PutPoolEntry(ctx context.Context, bizDate string, seq int16, cardID int64, lockedBy int64) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO daily_pool (biz_date,seq,card_id,locked_by,created_at) VALUES (?,?,?,?,?)`,
		bizDate, seq, cardID, lockedBy, time.Now().UTC().Format(tsLayout))
	if err != nil {
		if isUniqueErr(err) {
			return store.ErrDuplicatePoolSeq
		}
		return err
	}
	_, _ = r.db.ExecContext(ctx, `UPDATE cards SET status=? WHERE id=?`, string(domain.CardScheduled), cardID)
	return nil
}

// PublishPool 日切任务：把当日池内 scheduled 的卡置为 published。
// 返回实际发布的张数，供 pool_stock / today_not_ready 告警使用。
func (r *Repo) PublishPool(ctx context.Context, bizDate string) (int, error) {
	res, err := r.db.ExecContext(ctx, `
		UPDATE cards SET status=?, published_at=COALESCE(published_at,?)
		 WHERE status=? AND id IN (SELECT card_id FROM daily_pool WHERE biz_date=?)`,
		string(domain.CardPublished), time.Now().UTC().Format(tsLayout),
		string(domain.CardScheduled), bizDate)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// DailyPool 只返回池内「已发布」的卡（撤稿自动跳过，见技术方案 5.4）。
func (r *Repo) DailyPool(ctx context.Context, bizDate string) ([]domain.PoolEntry, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT p.biz_date, p.seq, p.card_id, c.priority
		  FROM daily_pool p
		  JOIN cards c ON c.id = p.card_id AND c.status = ?
		 WHERE p.biz_date = (SELECT MAX(biz_date) FROM daily_pool WHERE biz_date <= ?)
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
	res, err := r.db.ExecContext(ctx, `
		INSERT INTO user_card_draws (user_id,biz_date,card_id,pool_seq,drawn_at,client)
		VALUES (?,?,?,?,?,?)`,
		userID, bizDate, cardID, seq, at.UTC().Format(tsLayout), client)
	if err != nil {
		if isUniqueErr(err) {
			// (user_id, card_id) 冲突：这张已被自己或并发请求抽走，调用方应换下一张
			return nil, store.ErrDuplicateDraw
		}
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &domain.Draw{ID: id, UserID: userID, BizDate: bizDate, CardID: cardID, PoolSeq: seq, DrawnAt: at, Client: client}, nil
}

func (r *Repo) UserDrawsByDate(ctx context.Context, userID int64, bizDate string) ([]domain.Draw, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id,user_id,biz_date,card_id,pool_seq,drawn_at,COALESCE(client,'')
		  FROM user_card_draws WHERE user_id=? AND biz_date=? ORDER BY drawn_at, id`, userID, bizDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanDraws(rows)
}

func (r *Repo) UserDrawsPaged(ctx context.Context, userID int64, beforeID int64, limit int) ([]domain.Draw, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id,user_id,biz_date,card_id,pool_seq,drawn_at,COALESCE(client,'')
		  FROM user_card_draws
		 WHERE user_id=? AND (?=0 OR id < ?)
		 ORDER BY id DESC LIMIT ?`, userID, beforeID, beforeID, limit)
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
		var at string
		if err := rows.Scan(&d.ID, &d.UserID, &d.BizDate, &d.CardID, &d.PoolSeq, &at, &d.Client); err != nil {
			return nil, err
		}
		d.DrawnAt = parseTS(at)
		out = append(out, d)
	}
	return out, rows.Err()
}

func (r *Repo) DrawedCardIDs(ctx context.Context, userID int64) (map[int64]bool, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT card_id FROM user_card_draws WHERE user_id=?`, userID)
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

const cardCols = `id,card_no,status,grade,discipline,COALESCE(sub_topic,''),title,summary,lead_text,
	reading_minutes,verifier,verified_at,COALESCE(grade_rationale,''),source_count,published_at`

func (r *Repo) scanCard(row rowScanner) (*domain.Card, error) {
	var c domain.Card
	var status, grade, at string
	var pub sql.NullString
	err := row.Scan(&c.ID, &c.CardNo, &status, &grade, &c.Discipline, &c.SubTopic, &c.Title, &c.Summary,
		&c.LeadText, &c.ReadingMinutes, &c.Verifier, &at, &c.GradeRationale, &c.SourceCount, &pub)
	if err != nil {
		if err == sql.ErrNoRows {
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
		t := parseTS(pub.String)
		c.PublishedAt = &t
	}
	return &c, nil
}

func (r *Repo) GetCard(ctx context.Context, cardNo int32) (*domain.Card, error) {
	return r.scanCard(r.db.QueryRowContext(ctx, `SELECT `+cardCols+` FROM cards WHERE card_no=?`, cardNo))
}

func (r *Repo) GetCardByID(ctx context.Context, id int64) (*domain.Card, error) {
	return r.scanCard(r.db.QueryRowContext(ctx, `SELECT `+cardCols+` FROM cards WHERE id=?`, id))
}

func (r *Repo) CardBlocks(ctx context.Context, cardID int64) ([]domain.Block, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id,card_id,seq,type,COALESCE(grade,''),payload FROM card_blocks WHERE card_id=? ORDER BY seq`, cardID)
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
		SELECT id,card_id,seq,citation,COALESCE(url,''),peer_reviewed FROM card_sources WHERE card_id=? ORDER BY seq`, cardID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Source
	for rows.Next() {
		var s domain.Source
		var pr int
		if err := rows.Scan(&s.ID, &s.CardID, &s.Seq, &s.Citation, &s.URL, &pr); err != nil {
			return nil, err
		}
		s.PeerReviewed = pr == 1
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *Repo) PublishedCards(ctx context.Context, grades []domain.Grade, afterCardNo int32, limit int) ([]domain.Card, error) {
	q := `SELECT ` + cardCols + ` FROM cards WHERE status=? AND (published_at IS NULL OR published_at<=?) AND card_no<?`
	args := []any{string(domain.CardPublished), time.Now().UTC().Format(tsLayout), orMax(afterCardNo)}
	if len(grades) > 0 {
		q += ` AND grade IN (`
		for i, g := range grades {
			if i > 0 {
				q += ","
			}
			q += "?"
			args = append(args, string(g))
		}
		q += `)`
	}
	q += ` ORDER BY card_no DESC LIMIT ?`
	args = append(args, limit)

	rows, err := r.db.QueryContext(ctx, q, args...)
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
	rows, err := r.db.QueryContext(ctx, `SELECT grade, COUNT(*) FROM cards
		WHERE status=? AND (published_at IS NULL OR published_at<=?) GROUP BY grade`,
		string(domain.CardPublished), time.Now().UTC().Format(tsLayout))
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

// ---------- 投票 ----------

func (r *Repo) InsertPoll(ctx context.Context, p domain.Poll) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO user_card_polls (user_id,card_id,block_id,option_key,voted_at) VALUES (?,?,?,?,?)`,
		p.UserID, 0, p.BlockID, p.OptionKey, time.Now().UTC().Format(tsLayout))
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
	var at string
	err := r.db.QueryRowContext(ctx,
		`SELECT user_id,block_id,option_key,voted_at FROM user_card_polls WHERE user_id=? AND block_id=?`,
		userID, blockID).Scan(&p.UserID, &p.BlockID, &p.OptionKey, &at)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	p.VotedAt = parseTS(at)
	return &p, nil
}

func (r *Repo) IncrPollCounter(ctx context.Context, blockID int64, option string) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO poll_option_counters (block_id,option_key,votes) VALUES (?,?,1)
		ON CONFLICT(block_id,option_key) DO UPDATE SET votes = votes + 1`, blockID, option)
	return err
}

func (r *Repo) PollCounters(ctx context.Context, blockID int64) (map[string]int64, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT option_key,votes FROM poll_option_counters WHERE block_id=?`, blockID)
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
