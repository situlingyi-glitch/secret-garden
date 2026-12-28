// Package platform 是基础能力模块的骨架实现（i18n / 幂等 / outbox 编排入口）。
package platform

import (
	"context"

	"github.com/secret-garden/secret-garden/internal/modules/platform/api"
	"github.com/secret-garden/secret-garden/internal/platform/apperr"
)

// New 返回 api.Service 的占位实现。
func New() api.Service { return &service{} }

type service struct{}

func (s *service) Translate(ctx context.Context, in api.TranslateInput) (string, error) {
	return "", apperr.NotImplemented("platform.Translate")
}

func (s *service) SaveIdempotentResponse(ctx context.Context, in api.IdempotencyInput) error {
	return apperr.NotImplemented("platform.SaveIdempotentResponse")
}
