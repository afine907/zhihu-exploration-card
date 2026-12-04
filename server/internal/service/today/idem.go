package today

// 幂等层的实现已迁移到 idem_store.go 的 IdemStore 端口：
//   - NewMemIdemStore：进程内实现（单机 / 测试）
//   - newPGIdemStore：PostgreSQL 实现（多副本、容器重启不丢）
//
// 保留本文件仅为说明迁移原因，避免阅读者以为幂等依赖进程内状态。
//
// 语义要点（与 v0.2 一致）：
//   - 同一 (userID, key) 重放 → 返回首次结果的拷贝，IdempotentReplay=true
//   - 不同 key → 正常发新牌（连抽的语义基础）
//   - 拷贝返回，防止调用方修改污染缓存
