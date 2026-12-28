// Package api 定义 ledger（积分账本）模块的对外契约。
// 账本是平台中心：任何影响积分的动作都必须先经本模块落凭证。
package api

import (
	"context"
	"time"
)

// Service 是账本模块的服务契约。
type Service interface {
	// Wallet 返回可用 / 冻结 / 累计积分。
	Wallet(ctx context.Context, userID string) (*Wallet, error)
	// ListLots 返回积分批次（来源、剩余、到期）。
	ListLots(ctx context.Context, in ListLotsInput) ([]CreditLot, error)
	// QuoteUnlock 解锁试算，返回 quote_token（5 分钟有效）。
	QuoteUnlock(ctx context.Context, in QuoteUnlockInput) (*UnlockQuote, error)
	// Unlock 执行解锁：同事务扣费 + 写权益，幂等。
	Unlock(ctx context.Context, in UnlockInput) (*UnlockResult, error)
}

// Wallet 钱包摘要。
type Wallet struct {
	UserID    string
	Available int64
	Frozen    int64
	Total     int64
	Currency  string
}

// ListLotsInput 批次查询。
type ListLotsInput struct {
	UserID             string
	ExpiringWithinDays int
}

// CreditLot 积分批次。
type CreditLot struct {
	LotNo      string
	Bucket     string
	FundSource string
	Granted    int64
	Remaining  int64
	Status     string
	ExpiresAt  *time.Time
}

// UnlockScope 解锁范围。
type UnlockScope string

const (
	ScopeEpisode         UnlockScope = "episode"
	ScopeSeries          UnlockScope = "series"
	ScopeSeriesExtension UnlockScope = "series_extension"
)

// QuoteUnlockInput 试算入参。
type QuoteUnlockInput struct {
	UserID      string
	DramaID     string
	Scope       UnlockScope
	EpisodeNo   int
	CountryCode string
}

// UnlockQuote 试算结果。
type UnlockQuote struct {
	Scope      UnlockScope
	Credits    int64
	Balance    int64
	QuoteToken string
	ExpiresAt  time.Time
}

// UnlockInput 执行解锁入参；QuoteToken 用于价格变更保护。
type UnlockInput struct {
	UserID         string
	DramaID        string
	Scope          UnlockScope
	EpisodeNo      int
	QuoteToken     string
	CountryCode    string
	IdempotencyKey string
}

// UnlockResult 解锁结果。
type UnlockResult struct {
	TxnNo    string
	Scope    UnlockScope
	Unlocked []int
	Balance  int64
	Replayed bool
}
