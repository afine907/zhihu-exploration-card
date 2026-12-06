package today

import (
	"context"
	"database/sql"
	"encoding/json"
	"sync"
	"time"
)

// IdemStore 幂等记录端口。
//
// 为什么必须外置：连抽模型下「一次点击扣两张卡」是最贵的错误，
// 而进程内 map 在容器重启、多副本负载均衡、滚动发布时都会失效。
// 语义保持与技术方案 3.4 的 Redis SETNX + 回放一致：
//   - 同一 (userID, key) 命中 → 回放首次结果，不消耗池
//   - 首次返回后写入，供后续重放
type IdemStore interface {
	Lookup(ctx context.Context, userID int64, key string) (*View, bool, error)
	Save(ctx context.Context, userID int64, key string, v *View) error
}

// ---------- 内存实现（单机 / 测试）----------

// memIdemTTL 进程内幂等记录保留时长。幂等键只在一次点击的重试窗口内有意义，
// 24 小时足以覆盖网络重试，同时避免单机长期运行时 map 只增不减。
const memIdemTTL = 24 * time.Hour

// memIdemEntry 带过期时间；过期后 Lookup 视为未命中（与 Redis/PG 的 TTL 语义一致）。
type memIdemEntry struct {
	raw       []byte
	expiresAt time.Time
}

type memIdemStore struct {
	mu    sync.Mutex
	data  map[string]memIdemEntry
	now   func() time.Time
	saves uint64
}

// NewMemIdemStore 进程内幂等表。
func NewMemIdemStore() IdemStore {
	return &memIdemStore{data: make(map[string]memIdemEntry), now: time.Now}
}

func idemKey(userID int64, key string) string { return itoa64(userID) + ":" + key }

// pruneLocked 删除所有过期记录；调用方需持有锁。
func (s *memIdemStore) pruneLocked(now time.Time) {
	for key, entry := range s.data {
		if !now.Before(entry.expiresAt) {
			delete(s.data, key)
		}
	}
}

func (s *memIdemStore) Lookup(_ context.Context, userID int64, key string) (*View, bool, error) {
	now := s.now()
	s.mu.Lock()
	entry, ok := s.data[idemKey(userID, key)]
	if ok && !now.Before(entry.expiresAt) {
		delete(s.data, idemKey(userID, key))
		ok = false
	}
	s.mu.Unlock()
	if !ok {
		return nil, false, nil
	}
	return decodeView(entry.raw, true)
}

func (s *memIdemStore) Save(_ context.Context, userID int64, key string, v *View) error {
	raw, err := encodeView(v)
	if err != nil {
		return err
	}
	now := s.now()
	s.mu.Lock()
	s.data[idemKey(userID, key)] = memIdemEntry{raw: raw, expiresAt: now.Add(memIdemTTL)}
	s.saves++
	// 每 256 次写入顺带清理，避免只被写过一次的 key 永久占内存。
	if s.saves%256 == 0 {
		s.pruneLocked(now)
	}
	s.mu.Unlock()
	return nil
}

// ---------- PostgreSQL 实现 ----------

type pgIdemStore struct{ db *sql.DB }

// NewPGIdemStore 生产幂等表（多副本共享，重启不丢）。
func NewPGIdemStore(db *sql.DB) IdemStore { return &pgIdemStore{db: db} }

func (s *pgIdemStore) Lookup(ctx context.Context, userID int64, key string) (*View, bool, error) {
	var raw []byte
	err := s.db.QueryRowContext(ctx,
		`SELECT response FROM idempotency_records WHERE key=$1 AND user_id=$2`,
		idemKey(userID, key), userID).Scan(&raw)
	if err == sql.ErrNoRows {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return decodeView(raw, true)
}

func (s *pgIdemStore) Save(ctx context.Context, userID int64, key string, v *View) error {
	raw, err := encodeView(v)
	if err != nil {
		return err
	}
	// key 用 (userID:key) 复合前缀，避免不同用户碰撞；
	// user_id 单独存一份便于按用户清理。
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO idempotency_records (key, user_id, request_hash, response)
		VALUES ($1, $2, $3, $4::jsonb)
		ON CONFLICT (key) DO NOTHING`,
		idemKey(userID, key), userID, "draw:"+key, string(raw))
	return err
}

// idemPayload 是幂等回放的落库形态。
// JustDrawn.CardID 在 View 上是 json:"-"，不能直接序列化，
// 因此单独用一个带 json tag 的字段携带，否则重放会丢卡片 ID。
type idemPayload struct {
	View          `json:"view"`
	JustDrawnCard int64 `json:"justDrawnCardId,omitempty"`
}

func encodeView(v *View) ([]byte, error) {
	cp := *v
	cp.IdempotentReplay = false
	p := idemPayload{View: cp}
	if cp.JustDrawn != nil {
		p.JustDrawnCard = cp.JustDrawn.CardID
	}
	return json.Marshal(&p)
}

func decodeView(raw []byte, replay bool) (*View, bool, error) {
	var p idemPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, false, err
	}
	v := p.View
	if v.JustDrawn != nil {
		jd := *v.JustDrawn
		jd.CardID = p.JustDrawnCard
		v.JustDrawn = &jd
	}
	v.IdempotentReplay = replay
	return &v, true, nil
}
