// Package commerce 是交易模块的骨架实现。
package commerce

import (
	"context"

	"github.com/secret-garden/secret-garden/internal/modules/commerce/api"
	"github.com/secret-garden/secret-garden/internal/platform/apperr"
)

// New 返回 api.Service 的占位实现。
func New() api.Service { return &service{} }

type service struct{}

func (s *service) CreateOrder(ctx context.Context, in api.CreateOrderInput) (*api.Order, error) {
	return nil, apperr.NotImplemented("commerce.CreateOrder")
}

func (s *service) QuoteRefund(ctx context.Context, orderNo string) (*api.RefundQuote, error) {
	return nil, apperr.NotImplemented("commerce.QuoteRefund")
}

func (s *service) HandleWebhook(ctx context.Context, in api.WebhookInput) error {
	return apperr.NotImplemented("commerce.HandleWebhook")
}
