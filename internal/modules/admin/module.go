// Package admin 是管理后台模块的骨架实现。
package admin

import (
	"context"

	"github.com/secret-garden/secret-garden/internal/modules/admin/api"
	"github.com/secret-garden/secret-garden/internal/platform/apperr"
)

// New 返回 api.Service 的占位实现。
func New() api.Service { return &service{} }

type service struct{}

func (s *service) CheckPermission(ctx context.Context, in api.PermissionQuery) error {
	return apperr.NotImplemented("admin.CheckPermission")
}

func (s *service) PreviewSettlement(ctx context.Context, in api.SettlementQuery) (*api.SettlementPreview, error) {
	return nil, apperr.NotImplemented("admin.PreviewSettlement")
}
