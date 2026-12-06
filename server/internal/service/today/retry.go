package today

import (
	"context"
	"math/rand"
	"time"
)

// 发牌冲突后的退避工具。
//
// 为什么需要：并发连抽时多个请求会同时选中同一张「seq 最小且未抽」的卡，
// 只有一个能 INSERT 成功，其余撞 uk_draw_user_card 后立刻换下一张。
// 没有退避时这些请求会在同一毫秒内反复抢同一张卡，把往返次数放大到 O(并发数)。
// 5–25ms 的抖动足以把它们错开，又不影响用户体感（抽卡演出本来就有 1.6s）。

func jitterDelay() time.Duration {
	return time.Duration(5+rand.Int63n(21)) * time.Millisecond
}

// sleepCtx 可被请求取消打断的等待，避免客户端断开后还占着 goroutine 重试。
func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
