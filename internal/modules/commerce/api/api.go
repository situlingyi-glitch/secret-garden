// Package api 定义 commerce（交易）模块的对外契约。
package api

import (
	"context"
	"time"
)

// Service 是交易模块的服务契约。
type Service interface {
	// CreateOrder 创建充值订单（服务端快照汇率与税费，30 分钟有效）。
	CreateOrder(ctx context.Context, in CreateOrderInput) (*Order, error)
	// QuoteRefund 退款试算（按批次折算实付）。
	QuoteRefund(ctx context.Context, orderNo string) (*RefundQuote, error)
	// HandleWebhook 处理支付渠道回调（验签 + 状态机 CAS + 幂等）。
	HandleWebhook(ctx context.Context, in WebhookInput) error
}

// CreateOrderInput 下单入参。
type CreateOrderInput struct {
	UserID         string
	PackageID      string
	Channel        string
	CountryCode    string
	IdempotencyKey string
}

// Order 订单。
type Order struct {
	OrderNo     string
	Channel     string
	Currency    string
	AmountLocal float64
	Status      string
	ExpiresAt   time.Time
}

// RefundQuote 退款试算结果。
type RefundQuote struct {
	OrderNo           string
	Currency          string
	RefundableCredits int64
	RefundableAmount  float64
}

// WebhookInput 回调入参；Payload 与 Signature 原样透传，验签在渠道适配器内完成。
type WebhookInput struct {
	Channel   string
	Payload   []byte
	Signature string
}
