// Package moderation 是审核风控模块的骨架实现。
package moderation

import (
	"context"

	"github.com/secret-garden/secret-garden/internal/modules/moderation/api"
	"github.com/secret-garden/secret-garden/internal/platform/apperr"
)

// New 返回 api.Service 的占位实现。
func New() api.Service { return &service{} }

type service struct{}

func (s *service) SubmitReport(ctx context.Context, in api.ReportInput) (*api.ReportTicket, error) {
	return nil, apperr.NotImplemented("moderation.SubmitReport")
}

func (s *service) OpenCase(ctx context.Context, in api.CaseInput) (*api.Case, error) {
	return nil, apperr.NotImplemented("moderation.OpenCase")
}
