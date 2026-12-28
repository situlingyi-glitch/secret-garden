// Package api 定义 ledger（积分账本）模块的对外契约。
// 账本是平台中心：任何影响积分的动作都必须先经本模块落凭证。
//
// 口径依据：架构 v1.10 §4.6 / §4.10 / §4.11，ADR-015 / ADR-016 / ADR-017。
package api

import (
	"context"
	"time"
)

// Service 是账本模块的服务契约。
// 拆成三组能力：钱包读、解锁写、其余资金动作（发放 / 退款 / 冻结 / 过期 / 分账）。
type Service interface {
	// Wallet 返回可用 / 冻结 / 累计积分（§4.10 三桶）。
	Wallet(ctx context.Context, userID string) (*Wallet, error)
	// ListLots 返回积分批次（来源、剩余、到期）。
	ListLots(ctx context.Context, in ListLotsInput) ([]CreditLot, error)
	// QuoteUnlock 解锁试算，返回 quote_token（5 分钟有效，§4.6 价格变更保护）。
	QuoteUnlock(ctx context.Context, in QuoteUnlockInput) (*UnlockQuote, error)
	// Unlock 执行解锁：同事务扣费 + 写权益，幂等（§4.5 / §4.6）。
	Unlock(ctx context.Context, in UnlockInput) (*UnlockResult, error)

	// Grant 发放积分：建批次 + recharge/gift_* 凭证（§4.10 发放规则）。
	Grant(ctx context.Context, in GrantInput) (*GrantResult, error)
	// RefundQuote 退款试算：按批次折算实付（ADR-016）。
	RefundQuote(ctx context.Context, in RefundQuoteInput) (*RefundQuote, error)
	// Refund 执行退款：只退 paid 未消耗，写 refund + usage(revoke)。
	Refund(ctx context.Context, in RefundInput) (*RefundResult, error)

	// Freeze 冻结积分（AI 任务预扣，§4.7）。
	Freeze(ctx context.Context, in FreezeInput) (*Hold, error)
	// PreviewCancel 返回"将扣 N / 退 M"快照与确认令牌（PRD M4-8 硬要求）。
	PreviewCancel(ctx context.Context, in CancelPreviewInput) (*CancelPreview, error)
	// CancelTask 按确认令牌执行取消结算。
	CancelTask(ctx context.Context, in CancelTaskInput) (*SettleResult, error)
	// SettleTask 成功结算：按实际产出扣费，差额回原批次。
	SettleTask(ctx context.Context, in SettleInput) (*SettleResult, error)
	// ReleaseTask 失败/超时全额解冻。
	ReleaseTask(ctx context.Context, in ReleaseInput) (*SettleResult, error)

	// ExpireGiftLots 扫描过期赠送批次并转收入（每日 02:00 跑批）。
	ExpireGiftLots(ctx context.Context, limit int) (*ExpireResult, error)

	// GenerateStatement 生成某合同某国某期的版权结算单（§8.7）。
	GenerateStatement(ctx context.Context, in StatementInput) (*Statement, error)

	// Reconcile 对账：I3 两段校验（分桶余额 / 冻结桶）+ 批次冻结辅助校验；
	// 差异落 reconciliation_diff、冻结账户并告警（§4.8 / §4.11）。
	Reconcile(ctx context.Context, limit int) (*ReconcileReport, error)
}

// Wallet 钱包摘要。
type Wallet struct {
	UserID       string
	Available    int64 // purchased + gift
	Frozen       int64 // AI 任务冻结
	Total        int64 // Available + Frozen
	Currency     string
	ExpiringSoon int64 // 30 天内到期的可用赠送积分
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
	Source     string
	SourceRef  string
	Granted    int64
	Remaining  int64
	Frozen     int64
	Status     string
	PaidAmount float64
	UnitCost   float64
	Currency   string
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

// UnlockQuote 试算结果。CoveredFrom / CoveredThrough 是本次报价覆盖的集号区间。
type UnlockQuote struct {
	Scope          UnlockScope
	Credits        int64
	Balance        int64
	Shortage       int64
	CoveredFrom    int
	CoveredThrough int
	QuoteToken     string
	ExpiresAt      time.Time
}

// UnlockInput 执行解锁入参；QuoteToken 用于价格变更保护，IdempotencyKey 用于请求层幂等。
type UnlockInput struct {
	UserID         string
	DramaID        string
	Scope          UnlockScope
	EpisodeNo      int
	QuoteToken     string
	CountryCode    string
	IdempotencyKey string
}

// ConsumedLot 本次扣费命中的批次明细（API-OUTLINE §5 响应 consumed_lots）。
type ConsumedLot struct {
	LotNo          string
	FundSource     string
	Amount         int64
	SettlementBase float64
	ExpiresAt      *time.Time
}

// UnlockResult 解锁结果。Replayed / TokenReissued 对应 §4.6 幂等重放语义。
type UnlockResult struct {
	TxnNo              string
	Scope              UnlockScope
	Unlocked           []int
	Balance            int64
	ConsumedLots       []ConsumedLot
	SettlementBase     float64
	PlayToken          string
	PlayTokenExpiresAt time.Time
	EntitlementID      string
	Replayed           bool
	TokenReissued      bool
}

// GrantInput 发放积分入参（充值到账 / 活动赠送 / 补偿 / 调增）。
type GrantInput struct {
	UserID      string
	CountryCode string
	Bucket      string // purchased | gift
	FundSource  string // paid | gift | promo | compensation
	Source      string // recharge | gift_register | gift_invite | gift_campaign | compensation | adjust
	SourceRef   string
	Credits     int64
	PaidAmount  float64 // 用户实付（USD）；非 paid 必须为 0
	Currency    string
	ExpiresAt   *time.Time // gift 必填；purchased 必须为空
	IdemKey     string
}

// GrantResult 发放结果。
type GrantResult struct {
	LotNo   string
	TxnNo   string
	Balance int64
}

// RefundQuoteInput 退款试算入参；一次退款可横跨该用户多笔充值批次（§4.10 / C9）。
type RefundQuoteInput struct {
	UserID  string
	OrderNo string
}

// RefundLine 退款分摊明细（refund_allocation 前身）。
// SourceOrderNo 是该批次原始充值订单；Channel 来自该订单支付流水（缺失记 unknown）。
type RefundLine struct {
	LotNo         string
	FundSource    string
	SourceOrderNo string
	Channel       string
	Credits       int64
	UnitCost      float64
	Amount        float64
}

// RefundQuote 退款试算结果。
type RefundQuote struct {
	OrderNo           string
	RefundableCredits int64
	RefundableAmount  float64
	Currency          string
	GiftCredits       int64
	Breakdown         []RefundLine
	QuoteToken        string
	ExpiresAt         time.Time
}

// RefundInput 执行退款入参。OrderNo 只作为 origin_order_id 记录，不参与批次过滤。
type RefundInput struct {
	UserID     string
	OrderNo    string
	QuoteToken string
	IdemKey    string
}

// ChannelRefund 是按支付渠道拆分的退款金额（退款原路原币）。
type ChannelRefund struct {
	Channel  string
	Credits  int64
	Amount   float64
	Currency string
}

// RefundResult 退款结果。
type RefundResult struct {
	RefundNo string
	TxnNo    string
	Credits  int64
	Amount   float64
	Currency string
	Refunds  []ChannelRefund
}

// FreezeInput 冻结积分入参（按 FEFO 从批次划入 frozen_amount）。
type FreezeInput struct {
	UserID      string
	CountryCode string
	TaskNo      string
	Credits     int64
	IdemKey     string
}

// Hold 冻结单。
type Hold struct {
	HoldNo   string
	TaskNo   string
	Amount   int64
	Charged  int64
	Returned int64
	Status   string
}

// CancelPreviewInput 取消预览入参；ChargeCredits 由服务端按已产出计算后传入。
type CancelPreviewInput struct {
	UserID        string
	TaskNo        string
	ChargeCredits int64
}

// CancelPreview "将扣 N / 退 M" 快照；ConfirmToken 用于二次确认。
type CancelPreview struct {
	WillCharge   int64
	WillRefund   int64
	ConfirmToken string
	ExpiresAt    time.Time
}

// CancelTaskInput 确认取消入参。
type CancelTaskInput struct {
	UserID       string
	TaskNo       string
	ConfirmToken string
	IdemKey      string
}

// SettleInput 成功结算入参。
type SettleInput struct {
	UserID        string
	TaskNo        string
	ActualCredits int64
	IdemKey       string
}

// ReleaseInput 失败/超时全额解冻入参。
type ReleaseInput struct {
	UserID  string
	TaskNo  string
	IdemKey string
}

// SettleResult 结算结果。
type SettleResult struct {
	TxnNo      string
	Charged    int64
	Returned   int64
	HoldStatus string
}

// ExpireResult 过期跑批结果。
type ExpireResult struct {
	ExpiredLots int
	Credits     int64
}

// StatementInput 结算单生成入参；PeriodStart 取当月 1 日。
type StatementInput struct {
	ContractID  string
	CountryCode string
	PeriodStart time.Time
}

// StatementLine 结算明细行：fund_source 拆行，赠送行 shareable_credits=0。
type StatementLine struct {
	DramaID            string
	FundSource         string
	UnlockCount        int
	Credits            int64
	ShareableCredits   int64
	SettlementBaseUSD  float64
	AmountUSD          float64
	ShareRatioSnapshot float64
}

// Statement 结算单：当期与冲减两笔金额并列，payable = current + carry。
type Statement struct {
	StatementNo        string
	ContractID         string
	CountryCode        string
	PeriodStart        time.Time
	PeriodEnd          time.Time
	CurrentAmountUSD   float64
	CarryAdjustmentUSD float64
	PayableUSD         float64
	Lines              []StatementLine
}

// ReconcileDiff 是一条对账差异（落 reconciliation_diff，不允许改数抹平）。
type ReconcileDiff struct {
	Kind        string // i3_bucket | i3_frozen | lot_frozen
	SubjectType string // credit_account | credit_lot
	SubjectID   string
	ReasonCode  string
	Expected    int64
	Actual      int64
}

// ReconcileReport 对账结果。
type ReconcileReport struct {
	Checked           int
	Diffs             []ReconcileDiff
	SuspendedAccounts []string // 因差异被冻结的账户 ID
}
