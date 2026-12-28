// Package ledger 是积分账本模块的骨架实现。
package ledger

import (
	"context"

	"github.com/secret-garden/secret-garden/internal/modules/ledger/api"
	"github.com/secret-garden/secret-garden/internal/platform/apperr"
)

// New 返回 api.Service 的占位实现。
func New() api.Service { return &service{} }

type service struct{}

func (s *service) Wallet(ctx context.Context, userID string) (*api.Wallet, error) {
	return nil, apperr.NotImplemented("ledger.Wallet")
}

func (s *service) ListLots(ctx context.Context, in api.ListLotsInput) ([]api.CreditLot, error) {
	return nil, apperr.NotImplemented("ledger.ListLots")
}

func (s *service) QuoteUnlock(ctx context.Context, in api.QuoteUnlockInput) (*api.UnlockQuote, error) {
	return nil, apperr.NotImplemented("ledger.QuoteUnlock")
}

func (s *service) Unlock(ctx context.Context, in api.UnlockInput) (*api.UnlockResult, error) {
	return nil, apperr.NotImplemented("ledger.Unlock")
}
