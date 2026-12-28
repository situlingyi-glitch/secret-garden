// Package outbox 定义事务性发件箱（Transactional Outbox）的骨架边界。
//
// 设计口径（架构 §1.1 / §2.1）：业务事实与事件在同一事务内落库，
// 事务外由 worker 投递到 Redis Streams，消费侧按 event_id 幂等。
// 骨架阶段只定义结构与接口，不实现投递，也不建 outbox_event 表。
package outbox

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
)

// Event 是一条待投递的领域事件。
type Event struct {
	ID            string          // 全局唯一（ULID/UUIDv7），消费侧去重依据
	Type          string          // 如 unlock.recorded / drama.episodes_added
	SchemaVersion int             // 事件 schema 版本，消费方必须容忍新增字段
	AggregateType string          // 聚合类型，如 drama / user / order
	AggregateID   string          // 聚合 ID
	Payload       json.RawMessage // 事件体
	OccurredAt    time.Time
}

// Writer 在业务事务内写入事件，必须复用调用方的 pgx.Tx 以保证原子性。
type Writer interface {
	Write(ctx context.Context, tx pgx.Tx, events ...Event) error
}

// Dispatcher 由 worker 侧实现，负责取出待投递事件并投递。
type Dispatcher interface {
	Dispatch(ctx context.Context, limit int) (dispatched int, err error)
}

// NoopDispatcher 是骨架阶段的空实现：只记录事件，不投递。
// 接入 T1.3 账本内核时替换为基于 outbox_event 表的真实实现。
type NoopDispatcher struct {
	log *slog.Logger
}

// NewNoopDispatcher 构造空投递器。
func NewNoopDispatcher(log *slog.Logger) *NoopDispatcher {
	return &NoopDispatcher{log: log}
}

// Dispatch 实现 Dispatcher，始终返回 0。
func (d *NoopDispatcher) Dispatch(ctx context.Context, limit int) (int, error) {
	d.log.DebugContext(ctx, "outbox 投递未启用（骨架阶段）", slog.Int("limit", limit))
	return 0, nil
}
