package card

import (
	"context"
	"github.com/afine907/zhihu-exploration-card/server/internal/domain"
	"strings"
	"unicode/utf8"
)

type CommentsView struct {
	Items      []domain.Comment `json:"items"`
	Total      int              `json:"total"`
	NextCursor *int64           `json:"nextCursor"`
}

func (s *Svc) commentCard(ctx context.Context, userID int64, no int32) (*domain.Card, error) {
	c, err := s.repo.GetCard(ctx, no)
	if err != nil {
		return nil, err
	}
	if c.Status != domain.CardPublished && c.Status != domain.CardWithdrawn {
		return nil, domain.ErrCardNotFound
	}
	allowed, err := s.canRead(ctx, userID, c)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, domain.ErrCardNotUnlocked
	}
	return c, nil
}

func (s *Svc) Comments(ctx context.Context, userID int64, no int32, cursor int64) (*CommentsView, error) {
	c, err := s.commentCard(ctx, userID, no)
	if err != nil {
		return nil, err
	}
	if cursor < 0 {
		return nil, domain.ErrInvalidParam
	}
	items, total, err := s.repo.Comments(ctx, c.ID, cursor, 21)
	if err != nil {
		return nil, err
	}
	view := &CommentsView{Items: items, Total: total}
	if len(items) > 20 {
		view.Items = items[:20]
		id := view.Items[19].ID
		view.NextCursor = &id
	}
	for i := range view.Items {
		view.Items[i].IsMine = view.Items[i].UserID == userID
	}
	return view, nil
}

func (s *Svc) AddComment(ctx context.Context, userID int64, no int32, key, body string) (*domain.Comment, error) {
	body = strings.TrimSpace(body)
	if body == "" || utf8.RuneCountInString(body) > 500 || len(key) == 0 || len(key) > 128 {
		return nil, domain.ErrInvalidParam
	}
	c, err := s.commentCard(ctx, userID, no)
	if err != nil {
		return nil, err
	}
	if c.Status != domain.CardPublished {
		return nil, domain.ErrInvalidParam
	}
	item, err := s.repo.InsertComment(ctx, userID, c.ID, key, body)
	if err != nil {
		return nil, err
	}
	item.IsMine = true
	return item, nil
}
