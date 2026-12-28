// Package ledger 实现积分账本与解锁核心（架构 v1.10 §4.6 / §4.10 / §4.11）。
//
// 设计要点：
//   - 复式记账：每次资金动作落一条 credit_txn + 多条 credit_entry，借贷必然相等；
//   - 三桶账户（purchased / gift / frozen）按 bucket 升序加行锁，禁止负余额；
//   - 批次（credit_lot）按 FEFO 消耗，每条用户侧分录都带 lot_id 与折算实付；
//   - 解锁的扣费、权益、outbox 在同一事务内完成；playToken 在事务外签发，
//     幂等重放只回放业务结果并重新签发令牌（绝不回放旧 token）。
package ledger

import (
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/secret-garden/secret-garden/internal/modules/ledger/api"
	playbackapi "github.com/secret-garden/secret-garden/internal/modules/playback/api"
)

// defaultQuoteTTL 是试算令牌有效期（API-OUTLINE §5：5 分钟）。
const defaultQuoteTTL = 5 * time.Minute

// defaultIdemTTL 是请求层幂等记录的保留时长（§4.5：24h）。
const defaultIdemTTL = 24 * time.Hour

// Config 是账本模块依赖。
type Config struct {
	Pool        *pgxpool.Pool
	Playback    playbackapi.Service
	Now         func() time.Time
	QuoteSecret string
	QuoteTTL    time.Duration
	IdemTTL     time.Duration
	Logger      *slog.Logger
}

// New 构造账本模块。Playback 允许为空（例如纯账务的离线作业），此时不签发 playToken。
func New(cfg Config) api.Service {
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	quoteTTL := cfg.QuoteTTL
	if quoteTTL <= 0 {
		quoteTTL = defaultQuoteTTL
	}
	idemTTL := cfg.IdemTTL
	if idemTTL <= 0 {
		idemTTL = defaultIdemTTL
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &service{
		pool:        cfg.Pool,
		playback:    cfg.Playback,
		now:         now,
		quoteSecret: []byte(cfg.QuoteSecret),
		quoteTTL:    quoteTTL,
		idemTTL:     idemTTL,
		log:         logger,
	}
}

type service struct {
	pool        *pgxpool.Pool
	playback    playbackapi.Service
	now         func() time.Time
	quoteSecret []byte
	quoteTTL    time.Duration
	idemTTL     time.Duration
	log         *slog.Logger
}
